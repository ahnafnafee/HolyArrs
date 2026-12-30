package sources

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// night runs the scheduled missing search and every search it leads to, on
// one queue and without the waits between them and between retries.
func night(t *testing.T, f fixture, sr *Searcher, keepJobs ...bool) {
	t.Helper()
	if len(keepJobs) == 0 {
		exec(t, f, "DELETE FROM jobs")
	}
	q := jobs.New(f.s, jobs.Options{Workers: 1, BaseBackoff: time.Hour, PollInterval: 5 * time.Millisecond})
	sr.Queue = q
	sr.Register(q)
	ctx := context.Background()
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	if _, _, err := q.Enqueue(ctx, jobs.KindSearchMissing, nil, map[string]any{"scheduled": true}, "", domain.System); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		var left int
		if err := f.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE kind LIKE 'search_%' AND state IN ('queued', 'running')").Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left == 0 {
			return
		}
		exec(t, f, "UPDATE jobs SET run_after = created_at WHERE state = 'queued'")
	}
	t.Fatal("the night's searches did not finish")
}

// waiting counts the missing episodes, tracks and movies no nightly search got to yet.
func waiting(t *testing.T, f fixture) int {
	t.Helper()
	var n int
	if err := f.s.Read().QueryRow(`SELECT count(DISTINCT i.id) FROM items i JOIN slots s ON s.item_id = i.id
		WHERE s.state = 'wanted' AND i.last_searched_at IS NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// With two places a night, everything missing gets its turn within a few
// nights, whatever keeps some of it from being searched.
func TestNightlySearchReachesEverything(t *testing.T) {
	none := func(url.Values) []string { return nil }
	show := func(setup func(t *testing.T, f showFix)) func(t *testing.T) fixture {
		return func(t *testing.T) fixture {
			f := seedShow(t, (&tvServer{answer: none}).start(t), nil)
			if setup != nil {
				setup(t, f)
			}
			return f.fixture
		}
	}
	cases := []struct {
		name string
		seed func(t *testing.T) fixture
		left int // still waiting after six nights
	}{
		{"nothing special", show(nil), 0},
		// The two after it wait for it, and take no places meanwhile.
		{"season packs a few episodes at a time, and the next one is nowhere", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, "UPDATE titles SET pack_window = 1 WHERE id = ?", f.titleID)
		}), 2},
		{"season packs two episodes at a time, and the next ones are nowhere", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, "UPDATE titles SET pack_window = 2 WHERE id = ?", f.titleID)
		}), 1},
		// The two still in the pack come from it.
		{"a season pack is being fetched a few episodes at a time", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			fetchingPack(t, f, "downloading", "S01E01", "S01E02", "S01E03")
			exec(t, f.fixture, "UPDATE slots SET state = 'downloading' WHERE id = ?", f.slots["S01E01"])
		}), 2},
		{"the next episode is not in the pack that is still seeding", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			fetchingPack(t, f, "seeding", "S01E02", "S01E01")
			exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id IN (?, ?)", f.slots["S01E01"], f.slots["S01E02"])
		}), 0},
		{"better copies are looked for while their pack is still seeding", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			exec(t, f.fixture, "UPDATE settings SET value = 'true' WHERE grp = 'what_to_pick' AND key = 'missing_search_better'")
			fetchingPack(t, f, "seeding", "S01E03", "S01E01", "S01E02")
			exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id IN (?, ?, ?)", f.slots["S01E01"], f.slots["S01E02"], f.slots["S01E03"])
		}), 0},
		// The pack never gets a file with an episode nobody wants, so the other one in it is searched.
		{"the next episode shares its file in the pack with one that is switched off", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			fetchingPack(t, f, "seeding", "S01E01", "S01E02")
			exec(t, f.fixture, "UPDATE downloads SET pack_files = json_insert(pack_files, '$[1].items[#]', ?, '$[1].slots[#]', ?)", f.items["S01E03"], f.slots["S01E03"])
			exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id = ?", f.slots["S01E01"])
			exec(t, f.fixture, "UPDATE slots SET keep_up_to_date = 0 WHERE id = ?", f.slots["S01E03"])
		}), 1},
		// The show's list no longer has the third, so the pack never gets the file it shares with the second.
		{"the next episode shares its file in the pack with one that was removed", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			fetchingPack(t, f, "seeding", "S01E01", "S01E02")
			exec(t, f.fixture, "UPDATE downloads SET pack_files = json_insert(pack_files, '$[1].items[#]', ?, '$[1].slots[#]', ?)", f.items["S01E03"], f.slots["S01E03"])
			exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id = ?", f.slots["S01E01"])
			exec(t, f.fixture, "DELETE FROM slots WHERE id = ?", f.slots["S01E03"])
			exec(t, f.fixture, "DELETE FROM items WHERE id = ?", f.items["S01E03"])
		}), 0},
		// A search that cannot read its title gives up its turn too.
		{"a show that takes a few episodes at a time cannot be read", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			exec(t, f.fixture, "UPDATE titles SET created_at = 'damaged' WHERE id = ?", f.titleID)
		}), 0},
		{"the leftover files of a show cannot be read", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			exec(t, f.fixture, "UPDATE titles SET pack_window = 0 WHERE id = ?", f.titleID)
			damagedLeftover(t, f)
		}), 0},
		{"a movie that cannot be read", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, "UPDATE titles SET created_at = 'damaged' WHERE kind = 'movie'")
		}), 0},
		{"an artist that cannot be read", func(t *testing.T) fixture {
			f := seedArtist(t, (&musicServer{answer: none}).start(t))
			exec(t, f.fixture, "UPDATE titles SET created_at = 'damaged' WHERE kind = 'artist'")
			return f.fixture
		}, 0},
		// The removed one waits for a person, the third for the second.
		{"a person removed the download of the next episode", show(func(t *testing.T, f showFix) {
			seasonFirst(t, f)
			fetchingPack(t, f, "cleaned", "S01E01")
			exec(t, f.fixture, "UPDATE slots SET active_download_id = (SELECT id FROM downloads) WHERE id = ?", f.slots["S01E01"])
		}), 2},
		{"shows and movies whose tags no Source has", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE sources SET tags = '["anime"]'`)
		}), 0},
		{"albums whose tags no Source has", func(t *testing.T) fixture {
			f := seedArtist(t, (&musicServer{answer: none}).start(t))
			exec(t, f.fixture, `UPDATE sources SET tags = '["flac"]'`)
			return f.fixture
		}, 0},
		{"a movie with no words or ids to ask with", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE titles SET name = '$', source_ids = '{}' WHERE kind = 'movie'`)
		}), 0},
		{"the show Source refuses the login, the movie Source works", show(func(t *testing.T, f showFix) {
			secondSource(t, f.fixture, `["tv"]`, "login_refused")
		}), 0},
		{"the show Source is at its limit, the movie Source works", show(func(t *testing.T, f showFix) {
			secondSource(t, f.fixture, `["tv"]`, "rate_limited")
		}), 0},
		{"the album Source is gone, the movie Source works", func(t *testing.T) fixture {
			f := seedArtist(t, (&musicServer{answer: none}).start(t))
			secondSource(t, f.fixture, `["music"]`, "")
			return f.fixture
		}, 0},
		// Nothing can be searched, so nobody waits for the others and the order stays.
		{"the login of the only Source is refused", show(func(t *testing.T, f showFix) {
			exec(t, f.fixture, `UPDATE sources SET state = 'paused', pause_reason = 'login_refused'`)
		}), 5},
		{"the only Source is gone", func(t *testing.T) fixture {
			return seedShow(t, "http://127.0.0.1:1/api", nil).fixture
		}, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.seed(t)
			exec(t, f, "UPDATE settings SET value = '2' WHERE grp = 'what_to_pick' AND key = 'missing_search_count'")
			sr := &Searcher{Store: f.s, PackReady: ready(true), NoDownloadWaited: noDownloadWaited}
			for range 6 {
				night(t, f, sr)
			}
			if n := waiting(t, f); n != tc.left {
				t.Fatalf("%d still waiting for their first search after six nights, want %d", n, tc.left)
			}
		})
	}
}

// secondSource keeps the first Source for movies and adds one for kinds that is
// paused for why, or with no why does not answer.
func secondSource(t *testing.T, f fixture, kinds, why string) {
	t.Helper()
	src := &domain.Source{Name: "Second", Protocol: "torrent", Format: "torznab", URL: "http://127.0.0.1:1/api", AllowLocal: true,
		UseFor: domain.SourceUse{AutoSearch: true, HandSearch: true}, Categories: map[string][]int{}, Priority: 25, State: "enabled", Extra: map[string]string{}}
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "sources", src, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, f, `UPDATE sources SET kinds = '["movie"]' WHERE id = ?`, f.srcID)
	exec(t, f, `UPDATE sources SET kinds = ? WHERE id = ?`, kinds, src.ID)
	if why != "" {
		exec(t, f, `UPDATE sources SET state = 'paused', pause_reason = ? WHERE id = ?`, why, src.ID)
	}
}

// A show that takes a few episodes at a time has its next one searched the
// night after the one before it is found, however long that took.
func TestNightlySearchFollowsAFewAtATime(t *testing.T) {
	for _, missed := range []int{0, 1, 3} {
		t.Run(fmt.Sprintf("the first is missed %d nights more", missed), func(t *testing.T) {
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
			exec(t, f.fixture, "UPDATE titles SET pack_window = 1 WHERE id = ?", f.titleID)
			exec(t, f.fixture, "UPDATE settings SET value = '2' WHERE grp = 'what_to_pick' AND key = 'missing_search_count'")
			sr := &Searcher{Store: f.s, PackReady: ready(true), NoDownloadWaited: noDownloadWaited}
			for range missed {
				night(t, f.fixture, sr)
			}
			for i, l := range []string{"S01E01", "S01E02", "S01E03"} {
				night(t, f.fixture, sr)
				for k, e := range []string{"S01E01", "S01E02", "S01E03"} {
					var searched bool
					if err := f.s.Read().QueryRow("SELECT last_searched_at IS NOT NULL FROM items WHERE id = ?", f.items[e]).Scan(&searched); err != nil {
						t.Fatal(err)
					}
					if searched != (k <= i) {
						t.Fatalf("%s's night: %s searched %t", l, e, searched)
					}
				}
				exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id = ?", f.slots[l])
			}
			if n := waiting(t, f.fixture); n != 0 {
				t.Fatalf("%d others still waiting", n)
			}
		})
	}
}

// seasonFirst makes the show take one episode at a time and puts its first
// season before everything else in line.
func seasonFirst(t *testing.T, f showFix) {
	t.Helper()
	exec(t, f.fixture, "UPDATE titles SET pack_window = 1 WHERE id = ?", f.titleID)
	exec(t, f.fixture, "UPDATE slots SET id = id + 1000 WHERE item_id NOT IN (?, ?, ?)", f.items["S01E01"], f.items["S01E02"], f.items["S01E03"])
}

// damagedLeftover adds a leftover file to the show's folder that cannot be read.
func damagedLeftover(t *testing.T, f showFix) {
	t.Helper()
	reason, release := "name_disagrees", "Copper Valley - S01E02 - Un autre nom 2160p"
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "files", &mediafiles.File{SlotIDs: []int64{}, VersionID: f.verID, RelativePath: "Copper Valley/Season 01/" + release + ".mkv",
			Size: 1 << 30, AddedAt: time.Now().UTC(), Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &release, Origin: "found",
			PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, f.fixture, "UPDATE files SET added_at = 'damaged' WHERE version_id = ?", f.verID)
}

// fetchingPack adds the download of a season pack taken a few episodes at a
// time, in state, with the file of episode on switched on and those of off not.
func fetchingPack(t *testing.T, f showFix, state, on string, off ...string) {
	t.Helper()
	exec(t, f.fixture, `INSERT INTO downloaders (id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
		VALUES (1, 't', '{}', 't', '{}', 'qBittorrent', 'qbittorrent', 'torrent', 'http://127.0.0.1:1')`)
	exec(t, f.fixture, `INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, state, started_by, pack_files)
		VALUES ('t', '{}', 't', '{}', 1, 'pack', ?, '{}', '[]')`, state)
	add := `UPDATE downloads SET pack_files = json_insert(pack_files, '$[#]', json_object('items', json_array(?), 'slots', json_array(?), 'on', json(?)))`
	exec(t, f.fixture, add, f.items[on], f.slots[on], "true")
	for _, l := range off {
		exec(t, f.fixture, add, f.items[l], f.slots[l], "false")
	}
}
