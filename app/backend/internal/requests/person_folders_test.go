package requests

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

func personFolder(t *testing.T, r *rig, kind, label string) int64 {
	t.Helper()
	lf, err := library.AddFolder(context.Background(), r.st, library.FolderInput{Path: t.TempDir(), Kind: kind, Label: label}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return lf.ID
}

// A person's own folders take their approved movie and show asks; everyone
// else keeps the Request settings' folder, an approver's pick still wins,
// and a folder that is gone is skipped.
func TestPersonFoldersTakeTheirAsks(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	movies, shows := personFolder(t, r, "movie", "Ana movies"), personFolder(t, r, "show", "Ana shows")
	other := personFolder(t, r, "movie", "Other movies")
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Movie: movies, Show: shows}); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadPersonFolders(ctx, r.st.Read(), r.ana.UserID); err != nil || got != (PersonFolders{Movie: movies, Show: shows}) {
		t.Fatalf("read back %+v %v", got, err)
	}
	if got, _ := ReadPersonFolders(ctx, r.st.Read(), r.bo.UserID); got != (PersonFolders{}) {
		t.Fatalf("someone else has folders %+v", got)
	}
	// Saving folders leaves the person's limits and qualities alone.
	if err := SetPersonQualities(ctx, r.st, r.ana.UserID, PersonQualities{Movie: []string{QualityStandard}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := ReadPersonFolders(ctx, r.st.Read(), r.ana.UserID); got.Movie != movies {
		t.Fatalf("folders lost after qualities saved: %+v", got)
	}
	approve := func(res Result, err error, opt ApproveOptions) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		a := res.Ask
		if a.State == domain.AskAsked {
			if a, err = r.svc.Approve(ctx, a.ID, r.luis, opt); err != nil {
				t.Fatal(err)
			}
		}
		return copies(t, r, *a.TitleID)[0].folder
	}
	if f := func() int64 { res, err := r.svc.Ask(ctx, r.ana, "900002"); return approve(res, err, ApproveOptions{}) }(); f != movies {
		t.Fatalf("Ana's movie in folder %d, want %d", f, movies)
	}
	if f := func() int64 {
		res, err := r.svc.AskShow(ctx, r.ana, "tmdb:100", nil)
		return approve(res, err, ApproveOptions{})
	}(); f != shows {
		t.Fatalf("Ana's show in folder %d, want %d", f, shows)
	}
	set, _ := ReadSettings(ctx, r.st.Read())
	if f := func() int64 { res, err := r.svc.Ask(ctx, r.bo, "900003"); return approve(res, err, ApproveOptions{}) }(); f == movies {
		t.Fatalf("Bo's movie went to Ana's folder (settings folder %d)", set.LibraryFolderID)
	}
	if f := func() int64 {
		res, err := r.svc.Ask(ctx, r.ana, "693134")
		return approve(res, err, ApproveOptions{LibraryFolderID: other})
	}(); f != other {
		t.Fatalf("approver's folder lost: %d, want %d", f, other)
	}
	// Wrong kind and missing folders are refused; a folder removed later is skipped.
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Movie: shows}); !errors.Is(err, library.ErrNotMovieFolder) {
		t.Fatalf("show folder for movies: %v", err)
	}
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Show: 9999}); !errors.Is(err, library.ErrNoFolder) {
		t.Fatalf("missing folder: %v", err)
	}
	if err := SetPersonFolders(ctx, r.st, 9999, PersonFolders{}); err == nil {
		t.Fatal("no such user was saved")
	}
	gone := personFolder(t, r, "movie", "Gone")
	if err := SetPersonFolders(ctx, r.st, r.bo.UserID, PersonFolders{Movie: gone}); err != nil {
		t.Fatal(err)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM library_folders WHERE id = ?", gone)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if f := func() int64 { res, err := r.svc.Ask(ctx, r.bo, "900005"); return approve(res, err, ApproveOptions{}) }(); f == gone {
		t.Fatal("a removed folder was used")
	}
}

// A person's music folder takes their approved artist asks; a movie folder is
// refused as their music folder.
func TestPersonMusicFolderTakesTheirArtists(t *testing.T) {
	r := musicRig(t)
	ctx := context.Background()
	mine := personFolder(t, r, "music", "Ana music")
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Music: personFolder(t, r, "movie", "Movies")}); !errors.Is(err, library.ErrNotMusicFolder) {
		t.Fatalf("movie folder for music: %v", err)
	}
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Music: mine}); err != nil {
		t.Fatal(err)
	}
	res, err := r.svc.AskArtist(ctx, r.ana, "mbid:"+mArtist, []string{mLive})
	if err != nil {
		t.Fatal(err)
	}
	a := res.Ask
	if a.State == domain.AskAsked {
		if a, err = r.svc.Approve(ctx, a.ID, r.luis, ApproveOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if f := copies(t, r, *a.TitleID)[0].folder; f != mine {
		t.Fatalf("Ana's artist in folder %d, want %d", f, mine)
	}
}
