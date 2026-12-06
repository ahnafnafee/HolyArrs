package shows

import (
	"context"
	"errors"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A show kept in two languages, only some episodes asked for in each: the
// Spanish Version wants the episodes the show lists later, the main Version
// leaves them out, and each new episode's Slots say so. A Version that
// follows makes no choice, as before.
func TestVersionChoosesForEpisodesListedLater(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{Seasons: "none", NewSeasons: "none"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	es, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "es", LibraryFolderID: lf.ID, KeepUpToDate: &off, AudioLanguages: []string{"es"}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	fr, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "fr", LibraryFolderID: lf.ID, KeepUpToDate: &off, AudioLanguages: []string{"fr"}}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var main int64
	if err := s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ? AND is_main = 1", id).Scan(&main); err != nil {
		t.Fatal(err)
	}
	choose := func(versionID int64, choice string) (mediafiles.Version, error) {
		return library.EditVersion(ctx, s, id, versionID, library.VersionChange{NewEpisodes: &choice}, domain.System)
	}
	if v, err := choose(es.ID, library.NewEpisodesWant); err != nil || v.NewEpisodes == nil || *v.NewEpisodes != "want" {
		t.Fatalf("es: %+v %v", v.NewEpisodes, err)
	}
	if v, err := choose(main, library.NewEpisodesSkip); err != nil || v.NewEpisodes == nil || *v.NewEpisodes != "skip" {
		t.Fatalf("main: %+v %v", v.NewEpisodes, err)
	}
	if v, err := choose(fr.ID, library.NewEpisodesFollow); err != nil || v.NewEpisodes != nil {
		t.Fatalf("fr: %+v %v", v.NewEpisodes, err)
	}
	if _, err := choose(fr.ID, "sometimes"); !errors.Is(err, library.ErrNewEpisodes) {
		t.Fatalf("a fourth choice: %v", err)
	}

	sh := labShow("tmdb", "100")
	sh.Episodes = append(sh.Episodes, metadata.Episode{Season: 2, Number: 4, Name: "Later", AirDate: tm("2026-11-02T02:00:00Z"), AirDay: "2026-11-01", ID: "tmdb-204"})
	tmdb.set(sh, "tmdb:100")
	if out, err := svc.RefreshShow(ctx, id, domain.System, nil); err != nil || out.EpisodesAdded != 1 {
		t.Fatalf("refresh %+v %v", out, err)
	}
	item := episodes(t, s, id)["S02E04"].ItemID
	for versionID, want := range map[int64]*bool{es.ID: ptrBool(true), main: ptrBool(false), fr.ID: nil} {
		got, err := database.Select[mediafiles.Slot](ctx, s.Read(), "slots", "item_id = ? AND version_id = ?", item, versionID)
		if err != nil || len(got) != 1 {
			t.Fatalf("slots %+v %v", got, err)
		}
		if k := got[0].KeepUpToDate; (k == nil) != (want == nil) || k != nil && *k != *want {
			t.Errorf("Version %d: slot choice %v, want %v", versionID, k, want)
		}
	}
	// Episodes listed before keep what they had.
	old := episodes(t, s, id)["S01E01"].ItemID
	var n int
	if err := s.Read().QueryRow("SELECT count(*) FROM slots WHERE item_id = ? AND keep_up_to_date IS NOT NULL", old).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d earlier Slots got a choice (%v)", n, err)
	}
}

func ptrBool(b bool) *bool { return &b }

// A Version chosen when it is added keeps its choice. A special listed later
// stays as the specials setting says even in a Version that wants new
// episodes, and a look-only Version never wants them.
func TestVersionLaterChoiceSpecialsAndLookOnly(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	id, _, err := svc.AddShow(ctx, "tmdb:100", ShowAddOptions{Seasons: "all", NewSeasons: "all"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "bad", LibraryFolderID: lf.ID, NewEpisodes: "sometimes"}, nil, now, domain.System); !errors.Is(err, library.ErrNewEpisodes) {
		t.Fatalf("a fourth choice on add: %v", err)
	}
	es, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "es", LibraryFolderID: lf.ID, NewEpisodes: library.NewEpisodesWant}, nil, now, domain.System)
	if err != nil || es.NewEpisodes == nil || *es.NewEpisodes != "want" {
		t.Fatalf("add with want: %+v %v", es.NewEpisodes, err)
	}
	look, err := library.AddFolder(ctx, s, library.FolderInput{Path: t.TempDir(), Kind: "show", Label: "Look", LookOnly: true}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := library.AddVersion(ctx, s, id, library.VersionInput{Label: "ro", LibraryFolderID: look.ID, NewEpisodes: library.NewEpisodesWant}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}

	sh := labShow("tmdb", "100")
	sh.Episodes = append(sh.Episodes,
		metadata.Episode{Season: 0, Number: 9, Name: "Special", AirDate: tm("2026-11-02T02:00:00Z"), AirDay: "2026-11-01", ID: "tmdb-009"},
		metadata.Episode{Season: 2, Number: 4, Name: "Later", AirDate: tm("2026-11-02T02:00:00Z"), AirDay: "2026-11-01", ID: "tmdb-204"})
	tmdb.set(sh, "tmdb:100")
	if out, err := svc.RefreshShow(ctx, id, domain.System, nil); err != nil || out.EpisodesAdded != 2 {
		t.Fatalf("refresh %+v %v", out, err)
	}
	eps := episodes(t, s, id)
	for _, c := range []struct {
		ep      string
		version int64
		want    *bool
	}{{"S02E04", es.ID, ptrBool(true)}, {"S00E09", es.ID, nil}, {"S02E04", ro.ID, nil}} {
		got, err := database.Select[mediafiles.Slot](ctx, s.Read(), "slots", "item_id = ? AND version_id = ?", eps[c.ep].ItemID, c.version)
		if err != nil || len(got) != 1 {
			t.Fatalf("slots %+v %v", got, err)
		}
		if k := got[0].KeepUpToDate; (k == nil) != (c.want == nil) || k != nil && *k != *c.want {
			t.Errorf("%s in Version %d: slot choice %v, want %v", c.ep, c.version, k, c.want)
		}
	}
}
