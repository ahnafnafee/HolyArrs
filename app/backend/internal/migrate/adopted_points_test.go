package migrate

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A fully monitored show has no season or episode switches to trigger a
// second check after the import replaces the default Pick rules.
func TestMoveChecksAdoptedEpisodeAgainstImportedProfile(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	sh := cunk(map[string]string{"tmdb": "211", "tvdb": "414217", "imdb": "tt16867040"})
	aired := time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC)
	sh.Episodes = []metadata.Episode{{Season: 1, Number: 1, AirDate: &aired, AirDay: "2022-09-01"}}
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{sh}, "Cunk.on.Earth.S01E01.2160p.WEB-DL.mkv")
	i := len(l.snaps) - 1
	_, snap, err := Get(ctx, l.st, l.snaps[i])
	if err != nil {
		t.Fatal(err)
	}
	group := []string{"WEBDL-2160p", "Remux-2160p"}
	snap.Titles[0].ProfileID = 1
	snap.QualityProfiles = []Profile{{ID: 1, Name: "Lab UHD", Cutoff: "Remux-2160p", UpgradeAllowed: true,
		Qualities: group, CutoffQualities: group, Groups: [][]string{group},
		CutoffScore: 35000, Scores: map[string]int{"UHD": 21600}}}
	snap.CustomFormats = []Named{{ID: 1, Name: "UHD", Items: []map[string]any{{"name": "UHD", "kind": "ReleaseTitleSpecification", "value.value": "2160p"}}}}
	snap.finish()
	saved, err := Save(ctx, l.st, 1, snap)
	if err != nil {
		t.Fatal(err)
	}
	l.snaps[i] = saved.ID
	mv := l.move(t, Choices{})
	if got := lineOf(t, mv.Report, cunkKey); got.Result != ResAdopted {
		t.Fatalf("move %+v", got)
	}
	var id, slot int64
	var state mediafiles.SlotState
	if err := l.st.Read().QueryRow(`SELECT i.title_id, s.id, s.state FROM slots s
  JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id
  WHERE i.kind = 'episode' AND f.state = 'present' AND f.origin = 'adopted'`).Scan(&id, &slot, &state); err != nil {
		t.Fatal(err)
	}
	p, err := l.mv.Library.SlotPoints(ctx, id, slot)
	if err != nil || p.GoodEnoughPoints == nil || *p.GoodEnoughPoints != 35000 || p.Points != 21600 || !p.StepReached || !p.MeetsVersion || p.GoodEnough || state != mediafiles.SlotBetterWanted {
		t.Fatalf("adopted episode: %s %+v, %v", state, p, err)
	}
}

// A movie switched off in Radarr keeps its file without seeking a better one.
func TestMoveChecksUnmonitoredMovie(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	l := newMoveLabWith(t, withFormats)
	l.move(t, Choices{})
	if n := l.count(t, `SELECT count(*) FROM slots s JOIN files f ON f.id = s.file_id
   WHERE f.origin = 'adopted' AND f.state = 'present' AND s.state = 'in_library' AND s.good_enough = 0`); n != 1 {
		t.Fatalf("got %d settled movies below target, want one", n)
	}
	// A local profile with the same points must be outside the startup repair.
	if err := l.st.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE pick_rules SET body = json_remove(body, '$.synced') WHERE name = 'Ultra-HD'"); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET good_enough = 1 WHERE file_id IS NOT NULL")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := l.mv.Library.RecheckAdoptedPoints(ctx); err != nil || n != 0 {
		t.Fatalf("local profile: %d changes, %v", n, err)
	}
}
