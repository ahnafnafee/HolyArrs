package shows

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestRecheckAdoptedPoints(t *testing.T) {
	ctx := context.Background()
	t.Cleanup(func() { mediafiles.SetOwnTraits(nil) })
	svc, st, src, _ := addShowService(t)
	sh := labShow("tmdb", "100")
	sh.Episodes[0].Season, sh.Episodes[0].Number = 1, 3
	src.set(sh, "tmdb:100")
	lf := addShowFolder(t, st)
	target := 35000
	rules := mediafiles.FourK()
	rules.GoodEnoughPoints = &target
	in := library.ImportRulesInput{App: "sonarr", ProfileKey: "sonarr:lab:1", Name: "Lab UHD", Kinds: []string{"show"}, Body: rules,
		Traits: []library.ImportedTrait{{SourceID: "sonarr:lab:2", Name: "Premium", Specs: []mediafiles.OwnSpec{{Name: "Premium", Kind: "name", Value: "Premium"}}, Points: 35000}}}
	imp, err := library.ImportPickRules(ctx, st, in, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	const folder = "Lab Show (2025)"
	for _, file := range []string{"S01E01.2160p.WEB-DL", "S01E02.2160p", "S02E01.2160p.WEB-DL", "S02E02.2160p.WEB-DL", "S02E03.2160p.WEB-DL", "S01E03.Premium.2160p.WEB-DL"} {
		writeFile(t, filepath.Join(lf.Path, folder, "Lab.Show."+file+".mkv"), "video")
	}
	a := &ShowAdoption{FolderName: folder, LibraryPath: lf.Path}
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{LibraryFolderID: lf.ID, PickRulesID: imp.PickRules.ID, WhyAdded: "import", Seasons: library.SeasonsAll, Adopt: a}, domain.System)
	if err != nil || a.Episodes != 6 {
		t.Fatalf("adopted %d, unknown %v: %v", a.Episodes, a.Unknown, err)
	}
	eps := episodes(t, st, id)
	slots := map[string]mediafiles.Slot{}
	for key, ep := range eps {
		sl := slotRow(t, st, ep.SlotID)
		if sl.FileID == nil {
			t.Fatalf("no file for %s", key)
		}
		slots[key] = sl
	}
	// Recreate old flags, including files the repair must leave alone.
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE slots SET state='in_library', good_enough=1 WHERE version_id=?", slots["S01E01"].VersionID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE slots SET state='downloading' WHERE id=?", slots["S02E01"].ID); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE files SET state='missing' WHERE id=?", slots["S02E02"].FileID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE files SET origin='imported' WHERE id=?", slots["S02E03"].FileID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mediafiles.SetOwnTraits(nil)
	if err := library.LoadOwnTraits(ctx, st); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.RecheckAdoptedPoints(ctx); err != nil || n != 1 {
		t.Fatalf("repair: %d changes, %v", n, err)
	}
	for key, sl := range slots {
		state := mediafiles.SlotInLibrary
		switch key {
		case "S01E01":
			state = mediafiles.SlotBetterWanted
		case "S02E01":
			state = mediafiles.SlotDownloading
		}
		got := slotRow(t, st, sl.ID)
		if got.State != state || got.GoodEnough != (key != "S01E01") || got.FileID == nil || *got.FileID != *sl.FileID {
			t.Errorf("%s after repair: %+v", key, got)
		}
	}
	// A later change must survive the next start.
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET good_enough=1, state='in_library' WHERE id=?", slots["S01E01"].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.RecheckAdoptedPoints(ctx); err != nil || n != 0 {
		t.Fatalf("second start: %d changes, %v", n, err)
	}
}
