package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie from the release group "Extra" is adopted as the movie, and
// Radarr's record of it is taken. A real extra next to the movie is not.
func TestAdoptReleaseGroupExtra(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	const folder, file = "Heat (1995)", "Heat (1995) [Remux-1080p][AVC]-Extra.mkv"
	writeFile(t, filepath.Join(lf.Path, folder, file), strings.Repeat("h", 50))
	writeFile(t, filepath.Join(lf.Path, folder, "Heat (1995)-extra.mkv"), strings.Repeat("x", 90))
	plan, err := PlanAdopt(context.Background(), s.Read(), adoptTMDB, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m := byFolder(plan)[folder].Main; m != folder+"/"+file {
		t.Errorf("main file %q", m)
	}
	if _, ok := NamedMovieVideo(lf.Path, folder, file); !ok {
		t.Error("Radarr's record of the file was refused")
	}
	if _, ok := NamedMovieVideo(lf.Path, folder, "Heat (1995)-extra.mkv"); ok {
		t.Error("an extra was taken as the movie")
	}
}

// A rescan links a release from the group as the missing movie. Next to a
// linked movie, a video named this way is only noted as another copy.
func TestRescanReleaseGroupExtra(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	dir := filepath.Join(lf.Path, "Heat (1995)")
	first := filepath.Join(dir, "Heat (1995).mkv")
	writeFile(t, first, strings.Repeat("h", 50))
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	res, _ := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if res[0].Error != "" || res[0].TitleID == 0 {
		t.Fatalf("adopt %+v", res)
	}
	id := res[0].TitleID
	linked := func() string {
		t.Helper()
		var rel string
		if err := s.Read().QueryRowContext(ctx, `SELECT f.relative_path FROM slots s JOIN items i ON i.id = s.item_id JOIN files f ON f.id = s.file_id
			WHERE i.title_id = ? AND f.state = 'present'`, id).Scan(&rel); err != nil {
			return ""
		}
		return filepath.Base(rel)
	}
	rescan := func() {
		t.Helper()
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	const group = "Heat (1995) [Bluray-1080p]-Extra.mkv"
	writeFile(t, filepath.Join(dir, group), strings.Repeat("g", 90))
	rescan()
	if l := linked(); l != "Heat (1995).mkv" {
		t.Fatalf("the linked movie changed to %q", l)
	}
	var found mediafiles.File
	for name, f := range foundByName(t, s, id) {
		if name == group {
			found = f
		}
	}
	if r := reasonOf(found); r != "movie_has_file" {
		t.Fatalf("second video: reason %q", r)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	rescan()
	rescan()
	if l := linked(); l != group {
		t.Fatalf("linked %q after the movie's file went, want %q", l, group)
	}
}
