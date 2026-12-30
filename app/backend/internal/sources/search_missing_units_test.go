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

// addAlbums stores one artist with an album of each given track count, every track wanted.
func addAlbums(t *testing.T, f fixture, tracks ...int) (slots [][]int64) {
	t.Helper()
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		var pr, lf int64
		if err := tx.QueryRow("SELECT id FROM pick_rules WHERE name = ?", mediafiles.LosslessFirstName).Scan(&pr); err != nil {
			return err
		}
		if err := tx.QueryRow("SELECT id FROM library_folders LIMIT 1").Scan(&lf); err != nil {
			return err
		}
		ti := &mediafiles.Title{Kind: "artist", GateDriver: "none", Name: "Glass Harbour", SortName: "glass harbour",
			Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "musicbrainz", KeepUpToDate: true, NewPartsPolicy: "all",
			ReleaseGate: "released", MusicTypes: []string{"album"}, WhyAdded: "by_hand", Artwork: []string{}, Status: "running", State: "active"}
		if _, err := database.Insert(tx, "titles", ti, domain.System); err != nil {
			return err
		}
		v := &mediafiles.Version{TitleID: ti.ID, Label: "Main", PickRulesID: pr, LibraryFolderID: lf, FolderName: "Glass Harbour", KeepUpToDate: true, IsMain: true}
		if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
			return err
		}
		for a, n := range tracks {
			p := &mediafiles.Part{TitleID: ti.ID, Kind: "album", Name: fmt.Sprintf("Album %d", a+1), ReleaseType: ptr("album"), KeepUpToDate: true,
				Included: true, SourceIDs: map[string]string{}, Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}}
			if _, err := database.Insert(tx, "parts", p, domain.System); err != nil {
				return err
			}
			ids := []int64{}
			for k := 1; k <= n; k++ {
				it := &mediafiles.Item{TitleID: ti.ID, PartID: &p.ID, Kind: "track", Numbers: mediafiles.Numbers{Disc: ptr(1), Track: ptr(k)},
					Name: ptr("Track"), KeepUpToDate: true, SourceIDs: map[string]string{}}
				if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
					return err
				}
				sl := &mediafiles.Slot{ItemID: it.ID, VersionID: v.ID, State: mediafiles.SlotWanted}
				if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
					return err
				}
				ids = append(ids, sl.ID)
			}
			slots = append(slots, ids)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return slots
}

// searchedOn dates the last search of the Slots' items.
func searchedOn(t *testing.T, f fixture, day string, slots ...int64) {
	t.Helper()
	for _, id := range slots {
		exec(t, f, "UPDATE items SET last_searched_at = ? WHERE id = (SELECT item_id FROM slots WHERE id = ?)", day, id)
	}
}

// noSearches makes the queued searches do nothing, so none moves its items to the back of the line.
func noSearches(q *jobs.Queue) {
	for _, k := range []string{jobs.KindSearchSlot, jobs.KindSearchSeason, jobs.KindSearchAlbum} {
		q.Handle(k, func(context.Context, *jobs.Run) error { return nil })
	}
}

func TestHandleSearchMissing_LimitCountsSearches(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil) // a movie, season 1 with 3 episodes and one episode of season 2
	albums := addAlbums(t, f.fixture, 4, 3)
	searchedOn(t, f.fixture, "2020-01-01T00:00:00Z", albums[0]...)
	searchedOn(t, f.fixture, "2020-01-02T00:00:00Z", albums[1]...)
	sr := &Searcher{Store: f.s}
	run := func(limit string, params map[string]any, slots, queued, seasons, albums float64) {
		t.Helper()
		exec(t, f.fixture, "DELETE FROM jobs")
		setSetting(t, f.fixture, SettingMissingCount, limit)
		j := runKind(t, f.fixture, sr, jobs.KindSearchMissing, nil, params, noSearches)
		r := j.Result
		if j.State != "done" || r["slots"] != slots || r["queued"] != queued || r["seasons"] != seasons || r["albums"] != albums {
			t.Fatalf("limit %s: %s %+v", limit, j.State, r)
		}
	}
	// The movie, season 1 and the single episode are never searched, so they go first.
	run("3", nil, 5, 3, 1, 0)
	// With two more places, both albums follow, each counted once.
	run("5", nil, 12, 5, 1, 2)
	// Searched items go to the back, so the albums get their turn.
	searchedOn(t, f.fixture, "2021-01-01T00:00:00Z", f.slotID, f.slots["S01E01"], f.slots["S01E02"], f.slots["S01E03"], f.slots["S02E01"])
	run("2", nil, 7, 2, 0, 2)
	run("1", nil, 4, 1, 0, 1)
	// A limit of 0 queues nothing.
	run("0", nil, 0, 0, 0, 0)
	// A search started by hand is held to the bulk cap, counted the same way.
	exec(t, f.fixture, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('what_to_pick', 'bulk_search_cap', '2', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	run("0", map[string]any{"which": "missing"}, 7, 2, 0, 2)
	// Episodes of a show that takes a few at a time each count.
	sr.PackReady = func(context.Context, []string) bool { return true }
	exec(t, f.fixture, "UPDATE titles SET pack_window = 2 WHERE id = ?", f.titleID)
	searchedOn(t, f.fixture, "2019-01-01T00:00:00Z", f.slots["S01E01"], f.slots["S01E02"])
	run("2", nil, 2, 2, 0, 0)
}

// second4K gives every movie, season and album of the Library a 4K Version beside the first.
func second4K(t *testing.T, f fixture) {
	t.Helper()
	const cols = "created_at, created_by, updated_at, updated_by, title_id, pick_rules_id, library_folder_id, keep_up_to_date"
	exec(t, f, `INSERT INTO versions (`+cols+`, label, folder_name, is_main, four_k) SELECT `+cols+`, '4K', folder_name || ' 4K', 0, 1 FROM versions`)
	exec(t, f, `INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
		SELECT s.created_at, s.created_by, s.updated_at, s.updated_by, s.item_id, n.id, s.state FROM slots s
		JOIN versions v ON v.id = s.version_id JOIN versions n ON n.title_id = v.title_id AND n.four_k = 1 AND v.four_k = 0`)
}

// A Library with an HD and a 4K copy of everything has both looked for,
// also when the limit ends between the two each night.
func TestHandleSearchMissing_BothVersionsGetTheirTurn(t *testing.T) {
	for _, limit := range []string{"1", "2", "3"} {
		t.Run("limit "+limit, func(t *testing.T) {
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
			addAlbums(t, f.fixture, 2, 2)
			second4K(t, f.fixture)
			exec(t, f.fixture, `UPDATE sources SET kinds = '["movie","tv","music"]', categories = '{"movie":[2000],"tv":[5000],"music":[3000]}'`)
			setSetting(t, f.fixture, SettingMissingCount, limit)
			sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
			searched := map[string]bool{}
			for range 10 {
				night(t, f.fixture, sr)
				rows, err := f.s.Read().Query(`SELECT j.kind || ' ' || json_extract(j.subject, '$.id') || ' ' || COALESCE(json_extract(j.params, '$.version_id'), '') FROM jobs j
					WHERE j.kind IN ('search_slot', 'search_season', 'search_album') AND json_extract(j.params, '$.bulk') = 1`)
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					var k string
					if err := rows.Scan(&k); err != nil {
						t.Fatal(err)
					}
					searched[k] = true
				}
				rows.Close()
			}
			// The movie, season 1, the one episode of season 2 and two albums, each twice.
			if len(searched) != 10 {
				t.Fatalf("%d of 10 searches ever ran: %v", len(searched), searched)
			}
		})
	}
}

// openSeasons gives a show n seasons of eps aired missing episodes each. With
// air set, each also has two episodes to come: dated next month, or undated.
func openSeasons(t *testing.T, f showFix, n, eps int, air string) {
	t.Helper()
	exec(t, f.fixture, "UPDATE slots SET state = 'in_library'")
	exec(t, f.fixture, `INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, number, name, keep_up_to_date, included, source_ids, pressings, secondary_types)
		WITH RECURSIVE n(k) AS (SELECT 1 UNION ALL SELECT k + 1 FROM n WHERE k < ?)
		SELECT p.created_at, p.created_by, p.updated_at, p.updated_by, p.title_id, p.kind, n.k + 10, 'Season ' || (n.k + 10), 1, 1, '{}', '[]', '[]' FROM n, parts p WHERE p.id = ?`, n, f.parts[1])
	later := 0
	var on any
	if air != "" {
		later = 2
	}
	if air == "dated" {
		on = database.FormatTime(time.Now().AddDate(0, 1, 0))
	}
	exec(t, f.fixture, `INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, keep_up_to_date, source_ids, numbers, part_id, air_date)
		WITH RECURSIVE n(k) AS (SELECT 1 UNION ALL SELECT k + 1 FROM n WHERE k < ?)
		SELECT p.created_at, p.created_by, p.updated_at, p.updated_by, p.title_id, 'episode', 1, '{}', json_object('season', p.number, 'episode', n.k), p.id,
			CASE WHEN n.k <= ? THEN '2020-01-01T00:00:00Z' ELSE ? END FROM parts p, n WHERE p.number > 10`, eps+later, eps, on)
	exec(t, f.fixture, `INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
		SELECT i.created_at, i.created_by, i.updated_at, i.updated_by, i.id, ?, CASE WHEN i.air_date = '2020-01-01T00:00:00Z' THEN 'wanted' ELSE 'not_out_yet' END
		FROM items i JOIN parts p ON p.id = i.part_id WHERE p.number > 10`, f.verID)
}

// Seasons with no pack to find, and seasons held open by episodes to come, are
// searched one episode at a time. A night never searches more of them than the
// limit, and within a few nights each episode had its search.
func TestHandleSearchMissing_SeasonsShareTheLimit(t *testing.T) {
	for _, air := range []string{"", "dated", "undated"} {
		t.Run("to come: "+air, func(t *testing.T) {
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
			openSeasons(t, f, 6, 4, air)
			setSetting(t, f.fixture, SettingMissingCount, "4")
			sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
			alone, before := map[int64]bool{}, 0
			for n := range 10 {
				night(t, f.fixture, sr, true)
				got := queuedSearches(t, f.fixture)
				if len(got)-before > 4 || len(got) == before {
					t.Fatalf("night %d: %d episode searches, want 1 to 4", n+1, len(got)-before)
				}
				before = len(got)
				for _, id := range got {
					alone[id] = true
				}
			}
			if len(alone) != 24 {
				t.Fatalf("%d of 24 episodes had a search of their own in ten nights", len(alone))
			}
		})
	}
}

// Missing episodes have their own search before those that only want a better
// copy, unless the nightly search looks for better copies too.
func TestHandleSearchMissing_MissingEpisodesBeforeBetterCopies(t *testing.T) {
	for better, want := range map[string]string{"false": "S01E02", "true": "S01E01"} {
		t.Run("better copies "+better, func(t *testing.T) {
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
			exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id IN (?, ?)", f.slotID, f.slots["S02E01"])
			exec(t, f.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id = ?", f.slots["S01E01"])
			setSetting(t, f.fixture, SettingMissingCount, "1")
			setSetting(t, f.fixture, SettingMissingBetter, better)
			night(t, f.fixture, &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited})
			if got := queuedSearches(t, f.fixture); len(got) != 1 || got[0] != f.slots[want] {
				t.Fatalf("searched %v, want %s %d", got, want, f.slots[want])
			}
		})
	}
}

// A nightly season search that finds nothing goes on with single episodes,
// no more in one night than the limit, and every episode gets its turn.
func TestHandleSearchMissing_EpisodesAfterEmptySeasonShareTheLimit(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id IN (?, ?)", f.slotID, f.slots["S02E01"])
	sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
	setSetting(t, f.fixture, SettingMissingCount, "1")
	alone := map[int64]int{}
	for n := range 6 {
		night(t, f.fixture, sr, true)
		got := queuedSearches(t, f.fixture)
		if len(got) != n+1 {
			t.Fatalf("night %d: %d episode searches so far, want one a night", n+1, len(got))
		}
		alone[got[n]]++
		for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
			var why string
			if err := f.s.Read().QueryRow("SELECT COALESCE(last_reason, '') FROM slots WHERE id = ? AND state = 'wanted'", f.slots[l]).Scan(&why); err != nil || why != "no Release passed the Pick rules (0 found, 0 refused)" {
				t.Fatalf("night %d: %s says %q %v", n+1, l, why, err)
			}
		}
	}
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		if alone[f.slots[l]] != 2 {
			t.Fatalf("own searches in six nights: %v, want two each", alone)
		}
	}
	// A season a person or an approved request searches still goes on with every episode.
	exec(t, f.fixture, "DELETE FROM jobs")
	runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	if got := queuedSearches(t, f.fixture); len(got) != 3 {
		t.Fatalf("%d episode searches, want all 3", len(got))
	}
}

// Places a small season does not need go to the bigger ones.
func TestHandleSearchMissing_BigSeasonTakesPlacesLeft(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	openSeasons(t, f, 3, 8, "dated")
	exec(t, f.fixture, `UPDATE slots SET state = 'in_library' WHERE item_id IN (SELECT id FROM items
		WHERE json_extract(numbers, '$.season') IN (12, 13) AND json_extract(numbers, '$.episode') BETWEEN 3 AND 8)`)
	setSetting(t, f.fixture, SettingMissingCount, "9")
	night(t, f.fixture, &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited})
	if got := queuedSearches(t, f.fixture); len(got) != 9 {
		t.Fatalf("%d episode searches with 9 places for 8, 2 and 2 missing episodes, want 9", len(got))
	}
}

// An episode a leftover file may be takes none of the places.
func TestHandleSearchMissing_LeftoverEpisodeTakesNoPlace(t *testing.T) {
	for _, open := range []bool{false, true} {
		t.Run(fmt.Sprintf("still airing %t", open), func(t *testing.T) {
			f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
			exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id IN (?, ?)", f.slotID, f.slots["S02E01"])
			seasonOneLeftovers(t, f)
			exec(t, f.fixture, "DELETE FROM files WHERE relative_path NOT LIKE '%S01E01%'")
			if open {
				exec(t, f.fixture, "UPDATE items SET part_id = ?, numbers = json_set(numbers, '$.season', 1, '$.episode', 4) WHERE id = ?", f.parts[1], f.items["S02E02"])
			}
			setSetting(t, f.fixture, SettingMissingCount, "1")
			sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
			for range 4 {
				night(t, f.fixture, sr, true)
			}
			n := map[int64]int{}
			for _, id := range queuedSearches(t, f.fixture) {
				n[id]++
			}
			if n[f.slots["S01E01"]] != 0 || n[f.slots["S01E02"]] != 2 || n[f.slots["S01E03"]] != 2 {
				t.Fatalf("own searches in four nights %v, want none for S01E01 %d and two for the others", n, f.slots["S01E01"])
			}
		})
	}
}

// A request for a show searches every episode, also while the nightly search of
// the same season still waits with its few places.
func TestHandleSearchMissing_RequestKeepsEveryEpisode(t *testing.T) {
	f := seedShow(t, (&tvServer{answer: func(url.Values) []string { return nil }}).start(t), nil)
	exec(t, f.fixture, "UPDATE slots SET state = 'in_library' WHERE id IN (?, ?)", f.slotID, f.slots["S02E01"])
	setSetting(t, f.fixture, SettingMissingCount, "1")
	sr := &Searcher{Store: f.s, NoDownloadWaited: noDownloadWaited}
	waits := func() {
		exec(t, f.fixture, "UPDATE jobs SET state = 'queued', run_after = ? WHERE kind = ?", database.FormatTime(time.Now().Add(time.Hour)), jobs.KindSearchSeason)
	}
	seasons := func() (all, whole int) {
		t.Helper()
		if err := f.s.Read().QueryRow("SELECT count(*), COALESCE(SUM(json_extract(params, '$.alone') IS NULL), 0) FROM jobs WHERE kind = ?", jobs.KindSearchSeason).Scan(&all, &whole); err != nil {
			t.Fatal(err)
		}
		return all, whole
	}
	runKind(t, f.fixture, sr, jobs.KindSearchMissing, nil, nil, noSearches)
	waits()
	runKind(t, f.fixture, sr, jobs.KindSearchMissing, nil, nil, noSearches)
	if all, whole := seasons(); all != 1 || whole != 0 {
		t.Fatalf("after two nights %d season searches, %d without a limit, want the one that waits", all, whole)
	}
	runKind(t, f.fixture, sr, jobs.KindSearchMissing, nil, map[string]any{"title_id": float64(f.titleID)}, noSearches)
	if all, whole := seasons(); all != 2 || whole != 1 {
		t.Fatalf("after the request %d season searches, %d without a limit, want its own beside the nightly one", all, whole)
	}
}
