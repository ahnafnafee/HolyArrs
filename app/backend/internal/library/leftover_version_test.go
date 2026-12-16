package library

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// twoCuts is a movie whose folder holds two cuts, as #1790 has them:
// both found, neither linked.
func twoCuts(t *testing.T) (*Service, *database.Store, int64, mediafiles.LibraryFolder, map[string]LeftoverView) {
	t.Helper()
	svc, s, id, rel := movieWithFoundCopy(t, "")
	ctx := context.Background()
	v := versionsOf(t, s, id)[0]
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, s.Read(), "library_folders", v.LibraryFolderID, &lf); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(lf.Path, filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Dune Part Two (2024) - International Cut.mkv", "Dune Part Two (2024) - Extended Cut.mkv"} {
		writeFile(t, filepath.Join(lf.Path, v.FolderName, n), n)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	ls, err := svc.Leftovers(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]LeftoverView{}
	for _, l := range ls {
		if l.Reason == "movie_more_than_one" {
			by[filepath.Base(l.RelativePath)] = l
		}
	}
	if len(by) != 2 {
		t.Fatalf("leftovers %+v", ls)
	}
	return svc, s, id, lf, by
}

// #1790: a second cut in the movie's own folder becomes its own Version.
// Both cuts end up linked, each to its own Version, nothing on disk moves,
// and a rescan after keeps it so.
func TestLeftoverVersionTwoCutsOneFolder(t *testing.T) {
	svc, s, id, lf, by := twoCuts(t)
	ctx := context.Background()
	ext := by["Dune Part Two (2024) - Extended Cut.mkv"]
	v, err := svc.LeftoverVersion(ctx, id, ext.FileID, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if v.Label != "Extended Cut" || !v.SharedFolder {
		t.Fatalf("new Version %+v", v)
	}
	check := func(when string) {
		t.Helper()
		vs := versionsOf(t, s, id)
		if len(vs) != 2 || vs[0].FolderName != vs[1].FolderName || !vs[0].SharedFolder || !vs[1].SharedFolder {
			t.Fatalf("%s: versions %+v", when, vs)
		}
		linked := map[string]bool{}
		for _, sl := range slotsOf(t, s, id) {
			if sl.FileID == nil {
				t.Fatalf("%s: empty slot %+v", when, sl)
			}
			var f mediafiles.File
			if err := database.Get(ctx, s.Read(), "files", *sl.FileID, &f); err != nil {
				t.Fatal(err)
			}
			linked[filepath.Base(f.RelativePath)] = true
		}
		if len(linked) != 2 {
			t.Fatalf("%s: linked %v", when, linked)
		}
		if ls, _ := svc.Leftovers(ctx, id); len(ls) != 0 {
			t.Fatalf("%s: leftovers %+v", when, ls)
		}
		for name := range by {
			if _, err := os.Stat(filepath.Join(lf.Path, vs[0].FolderName, name)); err != nil {
				t.Fatalf("%s: %s moved: %v", when, name, err)
			}
		}
	}
	check("after")
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	check("after rescan")
}

// Only the same movie may share a folder: another movie's Version is still
// refused, and a file that is not a found cut cannot become a Version.
func TestLeftoverVersionRefusals(t *testing.T) {
	svc, s, id, _, by := twoCuts(t)
	ctx := context.Background()
	main := versionsOf(t, s, id)[0]
	other, err := AddMovie(ctx, s, metadata.Movie{Name: "Arrival", Year: 2016, IDs: map[string]string{"tmdb": "329865"}}, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddVersion(ctx, s, other, VersionInput{Label: "Cut", SharedWith: main.ID}, nil, now, domain.System); err == nil {
		t.Fatal("another movie shared this movie's folder")
	}
	if _, err := svc.LeftoverVersion(ctx, other, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, "", domain.System); !errors.Is(err, ErrNoSuchFile) {
		t.Fatalf("other title's file: %v", err)
	}
	v, err := svc.LeftoverVersion(ctx, id, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LeftoverVersion(ctx, id, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, "Again", domain.System); !errors.Is(err, ErrNotACut) {
		t.Fatalf("a linked file again: %v", err)
	}
	if got := len(versionsOf(t, s, id)); got != 2 {
		t.Fatalf("versions %d after %+v", got, v)
	}
}

// A name taken by another Version is refused and leaves nothing behind.
func TestLeftoverVersionTakenName(t *testing.T) {
	svc, s, id, _, by := twoCuts(t)
	ctx := context.Background()
	main := versionsOf(t, s, id)[0]
	if _, err := svc.LeftoverVersion(ctx, id, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, main.Label, domain.System); !errors.Is(err, ErrVersionLabel) {
		t.Fatalf("taken label: %v", err)
	}
	vs := versionsOf(t, s, id)
	if len(vs) != 1 || vs[0].SharedFolder {
		t.Fatalf("left behind %+v", vs)
	}
	if ls, _ := svc.Leftovers(ctx, id); len(ls) != 2 {
		t.Fatalf("leftovers %+v", ls)
	}
}

func TestCutName(t *testing.T) {
	for in, want := range map[string]string{
		"Movie Title (1994) - International Cut": "International Cut",
		"Movie Title (1994) - Extended Cut":      "Extended Cut",
		"Movie.Title.1994.Directors.Cut.1080p":   "Directors Cut",
		"Movie.Title.1994.1080p":                 "Other cut",
		"Movie Title (1994) - [bad]":             "Other cut",
	} {
		if got := CutName(in); got != want {
			t.Errorf("CutName(%q) = %q, want %q", in, got, want)
		}
	}
}

// A third cut put in the folder later still shows up as a leftover, and
// the two linked cuts stay as they are.
func TestLeftoverVersionThirdCutFound(t *testing.T) {
	svc, s, id, lf, by := twoCuts(t)
	ctx := context.Background()
	if _, err := svc.LeftoverVersion(ctx, id, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, "", domain.System); err != nil {
		t.Fatal(err)
	}
	folder := versionsOf(t, s, id)[0].FolderName
	writeFile(t, filepath.Join(lf.Path, folder, "Dune Part Two (2024) - Theatrical Cut.mkv"), "third")
	for range 2 {
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	ls, err := svc.Leftovers(ctx, id)
	if err != nil || len(ls) != 1 || filepath.Base(ls[0].RelativePath) != "Dune Part Two (2024) - Theatrical Cut.mkv" || ls[0].Reason != "movie_has_file" {
		t.Fatalf("leftovers %+v %v", ls, err)
	}
	for _, sl := range slotsOf(t, s, id) {
		if sl.FileID == nil || *sl.FileID == ls[0].FileID {
			t.Fatalf("slot %+v", sl)
		}
	}
}

// The route answers the new Version's label, and 409 for a file that is
// not a leftover cut.
func TestLeftoverVersionRoute(t *testing.T) {
	svc, s, id, _, by := twoCuts(t)
	h := &OrganiseHandlers{OrganiseDeps{Store: s, Lib: svc,
		TitleID: func(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool) {
			var tt mediafiles.Title
			return tt, database.Get(r.Context(), s.Read(), "titles", id, &tt) == nil
		},
		Fail: func(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusInternalServerError) }}}
	call := func(fid int64, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/titles/1/leftovers/x/version", strings.NewReader(body))
		r.SetPathValue("fid", strconv.FormatInt(fid, 10))
		w := httptest.NewRecorder()
		h.leftoverVersion(w, r)
		return w
	}
	fid := by["Dune Part Two (2024) - Extended Cut.mkv"].FileID
	if w := call(fid, `{"label":"Extended"}`); w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"label":"Extended"`) {
		t.Fatalf("make: %d %s", w.Code, w.Body)
	}
	if w := call(fid, `{"label":"Again"}`); w.Code != http.StatusConflict {
		t.Fatalf("again: %d %s", w.Code, w.Body)
	}
	if w := call(999999, ``); w.Code != http.StatusNotFound {
		t.Fatalf("no file: %d %s", w.Code, w.Body)
	}
}
