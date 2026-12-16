package migrate

import (
	"database/sql"

	"context"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func TestUnmonitoredMovieTurnsOffMainVersionAndItem(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Titles[0].Monitored = false
	})
	_ = l.move(t, Choices{})

	var titleKept, versionKept, itemKept bool
	err := l.st.Read().QueryRow(`SELECT t.keep_up_to_date, v.keep_up_to_date, i.keep_up_to_date
		FROM titles t
		JOIN versions v ON v.title_id = t.id AND v.is_main = 1
		JOIN items i ON i.title_id = t.id
		WHERE t.kind = 'movie'`).Scan(&titleKept, &versionKept, &itemKept)
	if err != nil {
		t.Fatal(err)
	}
	if titleKept || versionKept || itemKept {
		t.Fatalf("unmonitored movie kept flags = title:%v version:%v item:%v; want all false", titleKept, versionKept, itemKept)
	}
}

func TestFourKSonarrCarriesSeasonAndEpisodeChoicesAndOnly4KShow(t *testing.T) {
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	right.Seasons = []metadata.Season{{Number: 1, Name: "Season 1"}, {Number: 2, Name: "Season 2"}}
	right.Episodes = []metadata.Episode{
		{Season: 1, Number: 1, AirDate: &aired, AirDay: "2022-09-01"},
		{Season: 1, Number: 2, AirDate: &aired, AirDay: "2022-09-01"},
		{Season: 2, Number: 1, AirDate: &aired, AirDay: "2022-09-01"},
	}

	// 1080p Sonarr: show unmonitored, season 1 monitored (ep 2 unmonitored), season 2 unmonitored.
	// 4K Sonarr: show monitored, season 1 unmonitored, season 2 monitored.
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, cunkFiles...)
	// Update the 1080p Sonarr snapshot so the show is unmonitored in 1080p, season 2 is off, and S01E02 is off.
	sonarrIdx := len(l.snaps) - 1
	_, snap1080, err := Get(context.Background(), l.st, l.snaps[sonarrIdx])
	if err != nil {
		t.Fatal(err)
	}
	snap1080.Titles[0].Monitored = false
	snap1080.Titles[0].Seasons = []Season{{Number: 1, Monitored: true}, {Number: 2, Monitored: false}}
	snap1080.Titles[0].EpisodesOff = []sources.EpisodeNumber{{Season: 1, Episode: 2}}
	snap1080.finish()
	saved1080, err := Save(context.Background(), l.st, 1, snap1080)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps[sonarrIdx] = saved1080.ID

	tv4k := t.TempDir()
	uhd := &Snapshot{
		Kind:            Sonarr,
		Via:             ViaAPI,
		Folders:         []Folder{{Path: "/tv4k"}},
		QualityProfiles: []Profile{{ID: 2, Name: "Ultra-HD", Cutoff: "Remux-2160p"}},
		Titles: []Title{{
			SourceID:  1,
			Kind:      "show",
			Name:      "Cunk on Earth",
			Year:      2022,
			IDs:       cunkSonarr,
			Path:      "/tv4k/Cunk on Earth",
			Monitored: true,
			ProfileID: 2,
			Seasons:   []Season{{Number: 1, Monitored: false}, {Number: 2, Monitored: true}},
		}},
	}
	uhd.finish()
	saved4k, err := Save(context.Background(), l.st, 1, uhd)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = append(l.snaps, saved4k.ID)
	l.rules = append(l.rules, PathRule{From: "/tv4k", To: filepath.ToSlash(tv4k)})

	_ = l.move(t, Choices{})

	var titleKept, mainKept, fourKKept bool
	if err := l.st.Read().QueryRow(`SELECT t.keep_up_to_date, vm.keep_up_to_date, v4.keep_up_to_date
		FROM titles t
		JOIN versions vm ON vm.title_id = t.id AND vm.is_main = 1
		JOIN versions v4 ON v4.title_id = t.id AND v4.four_k = 1
		WHERE t.kind = 'show'`).Scan(&titleKept, &mainKept, &fourKKept); err != nil {
		t.Fatal(err)
	}
	if !titleKept || mainKept || !fourKKept {
		t.Fatalf("4K-only show kept flags = title:%v main:%v 4k:%v; want true, false, true", titleKept, mainKept, fourKKept)
	}

	// Check effective SlotKeptSQL on the 4K Version: S01E01 & S01E02 must be off, S02E01 must be on.
	itemKeptSQL := "i.keep_up_to_date = 1 AND (p.id IS NULL OR p.keep_up_to_date = 1)"
	rows, err := l.st.Read().Query(`SELECT json_extract(i.numbers, '$.season'), json_extract(i.numbers, '$.episode'),
		` + mediafiles.SlotKeptSQL(itemKeptSQL) + `
		FROM slots s
		JOIN versions v ON v.id = s.version_id AND v.four_k = 1
		JOIN items i ON i.id = s.item_id
		LEFT JOIN parts p ON p.id = i.part_id
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[sources.EpisodeNumber]bool{}
	for rows.Next() {
		var s, e int
		var kept bool
		if err := rows.Scan(&s, &e, &kept); err != nil {
			t.Fatal(err)
		}
		got[sources.EpisodeNumber{Season: s, Episode: e}] = kept
	}
	want := map[sources.EpisodeNumber]bool{
		{Season: 1, Episode: 1}: false,
		{Season: 1, Episode: 2}: false,
		{Season: 2, Episode: 1}: true,
	}
	for ep, w := range want {
		if got[ep] != w {
			t.Errorf("4K slot S%02dE%02d kept = %v, want %v (all: %+v)", ep.Season, ep.Episode, got[ep], w, got)
		}
	}
}

func fourKShowLab(t *testing.T, mon1080 bool, s4k []Season) *moveLab {
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	right := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	right.Seasons = []metadata.Season{{Number: 1, Name: "Season 1"}, {Number: 2, Name: "Season 2"}}
	right.Episodes = []metadata.Episode{
		{Season: 1, Number: 1, AirDate: &aired, AirDay: "2022-09-01"},
		{Season: 1, Number: 2, AirDate: &aired, AirDay: "2022-09-01"},
		{Season: 2, Number: 1, AirDate: &aired, AirDay: "2022-09-01"},
	}

	// 1080p Sonarr: show unmonitored, season 1 monitored (ep 2 unmonitored), season 2 unmonitored.
	// 4K Sonarr: show monitored, season 1 unmonitored, season 2 monitored.
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{right}, cunkFiles...)
	// Update the 1080p Sonarr snapshot so the show is unmonitored in 1080p, season 2 is off, and S01E02 is off.
	sonarrIdx := len(l.snaps) - 1
	_, snap1080, err := Get(context.Background(), l.st, l.snaps[sonarrIdx])
	if err != nil {
		t.Fatal(err)
	}
	snap1080.Titles[0].Monitored = mon1080
	snap1080.Titles[0].Seasons = []Season{{Number: 1, Monitored: true}, {Number: 2, Monitored: false}}
	snap1080.Titles[0].EpisodesOff = []sources.EpisodeNumber{{Season: 1, Episode: 2}}
	snap1080.finish()
	saved1080, err := Save(context.Background(), l.st, 1, snap1080)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps[sonarrIdx] = saved1080.ID

	tv4k := t.TempDir()
	uhd := &Snapshot{
		Kind:            Sonarr,
		Via:             ViaAPI,
		Folders:         []Folder{{Path: "/tv4k"}},
		QualityProfiles: []Profile{{ID: 2, Name: "Ultra-HD", Cutoff: "Remux-2160p"}},
		Titles: []Title{{
			SourceID:  1,
			Kind:      "show",
			Name:      "Cunk on Earth",
			Year:      2022,
			IDs:       cunkSonarr,
			Path:      "/tv4k/Cunk on Earth",
			Monitored: true,
			ProfileID: 2,
			Seasons:   s4k,
		}},
	}
	uhd.finish()
	saved4k, err := Save(context.Background(), l.st, 1, uhd)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps = append(l.snaps, saved4k.ID)
	l.rules = append(l.rules, PathRule{From: "/tv4k", To: filepath.ToSlash(tv4k)})

	return l
}

const fourKSlotsQ = `SELECT group_concat(x,' ') FROM (SELECT 'S'||json_extract(i.numbers,'$.season')||'E'||json_extract(i.numbers,'$.episode')||':main='||(COALESCE(s.keep_up_to_date,(i.keep_up_to_date=1 AND (p.id IS NULL OR p.keep_up_to_date=1)) AND v.keep_up_to_date=1))||',4k='||(SELECT COALESCE(s4.keep_up_to_date,(i.keep_up_to_date=1 AND (p.id IS NULL OR p.keep_up_to_date=1)) AND v4.keep_up_to_date=1) FROM slots s4 JOIN versions v4 ON v4.id=s4.version_id WHERE s4.item_id=i.id AND v4.four_k=1) AS x
	FROM slots s JOIN versions v ON v.id=s.version_id AND v.is_main=1 JOIN items i ON i.id=s.item_id LEFT JOIN parts p ON p.id=i.part_id ORDER BY i.id)`

func fourKSlots(t *testing.T, l *moveLab) string {
	var s, title string
	if err := l.st.Read().QueryRow(fourKSlotsQ).Scan(&s); err != nil {
		t.Fatal(err)
	}
	_ = l.st.Read().QueryRow("SELECT keep_up_to_date FROM titles WHERE kind='show'").Scan(&title)
	return "title=" + title + " " + s
}

// TestFourKSonarrChoicesWhenBothAppsKeepTheShow: both apps keep the show; the
// 4K copy follows the 4K Sonarr's seasons, the main copy the 1080p one's, and
// importing again changes nothing.
func TestFourKSonarrChoicesWhenBothAppsKeepTheShow(t *testing.T) {
	l := fourKShowLab(t, true, []Season{{Number: 1, Monitored: false}, {Number: 2, Monitored: true}})
	const want = "title=1 S1E1:main=1,4k=0 S1E2:main=0,4k=0 S2E1:main=0,4k=1"
	l.move(t, Choices{})
	if got := fourKSlots(t, l); got != want {
		t.Fatalf("first import: %s, want %s", got, want)
	}
	l.move(t, Choices{})
	if got := fourKSlots(t, l); got != want {
		t.Fatalf("second import: %s, want %s", got, want)
	}
}

// TestFourKSonarrSeasonItDoesNotList: a season newer than the 4K Sonarr's
// data follows the main copy, not switched on for 4K alone.
func TestFourKSonarrSeasonItDoesNotList(t *testing.T) {
	l := fourKShowLab(t, true, []Season{{Number: 1, Monitored: true}})
	l.move(t, Choices{})
	if got, want := fourKSlots(t, l), "title=1 S1E1:main=1,4k=1 S1E2:main=0,4k=1 S2E1:main=0,4k=0"; got != want {
		t.Fatalf("%s, want %s", got, want)
	}
}

// TestFourKSonarrChoicesAfterARestart: a move that made the show and stopped
// before its 4K copy brings the 4K Sonarr's choices when it resumes.
func TestFourKSonarrChoicesAfterARestart(t *testing.T) {
	l := fourKShowLab(t, false, []Season{{Number: 1, Monitored: false}, {Number: 2, Monitored: true}})
	mv := l.move(t, Choices{})
	const want = "title=1 S1E1:main=0,4k=0 S1E2:main=0,4k=0 S2E1:main=0,4k=1"
	if got := fourKSlots(t, l); got != want {
		t.Fatalf("first import: %s, want %s", got, want)
	}
	ctx := context.Background()
	var id, fourK int64
	if err := l.st.Read().QueryRow("SELECT title_id, id FROM versions WHERE four_k = 1").Scan(&id, &fourK); err != nil {
		t.Fatal(err)
	}
	// As if the move had stopped before the 4K copy: the title as the 1080p app had it.
	if err := l.st.Write(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{"DELETE FROM slots WHERE version_id = ?", "DELETE FROM versions WHERE id = ?"} {
			if _, err := tx.Exec(q, fourK); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE versions SET keep_up_to_date = 1 WHERE title_id = ?", id); err != nil {
			return err
		}
		return SetKeepUpToDateTx(tx, id, false)
	}); err != nil {
		t.Fatal(err)
	}
	it := item(t, l.plan(t), GroupTitles, cunkKey)
	same := &run{m: l.mv, ctx: ctx, move: mv.ID, by: domain.Actor{Kind: "user", ID: 1}}
	d := same.finishMovedTitle(id, it.Key, it.Title)
	if got := fourKSlots(t, l); got != want {
		t.Fatalf("resumed: %s, want %s (line %q)", got, want, d)
	}
}
