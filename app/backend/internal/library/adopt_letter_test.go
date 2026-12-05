package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Letter folders (A, 0-9, #) are looked inside even when they hold one movie
// or movie folders with no year (#1351).
func TestLetterFoldersAreLookedInside(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  string
	}{
		{"one movie folder, no year", []string{"A/Alien/alien.mkv"}, "A/Alien"},
		{"no year, video one level deeper", []string{"B/Big Movie/Disc 1/a.mkv", "B/Big Movie/Disc 2/b.mkv"}, "B/Big Movie"},
		{"video in a Feature folder", []string{"F/Fargo/Feature/f.mkv"}, "F/Fargo"},
		{"several letters", []string{"A/Alien/a.mkv", "B/Brazil/b.mkv", "B/Babe/c.mkv"}, "A/Alien,B/Babe,B/Brazil"},
		{"lowercase letter", []string{"a/Alien/alien.mkv"}, "a/Alien"},
		{"digit folder", []string{"0/2001 A Space Odyssey/a.mkv"}, "0/2001 A Space Odyssey"},
		{"0-9 folder as the naming writes it", []string{"0-9/12 Angry Men/a.mkv"}, "0-9/12 Angry Men"},
		{"hash folder", []string{"#/(500) Days/a.mkv"}, "#/(500) Days"},
		{"accented letter", []string{"É/Été/a.mkv"}, "É/Été"},
		{"letter folders under a parent", []string{"A-Z/D/Dune/d.mkv"}, "A-Z/D/Dune"},
		{"one loose movie file is offered", []string{"C/Cars (2006).mkv"}, "C/Cars (2006).mkv"},
		{"loose file next to a movie folder", []string{"C/Cars (2006).mkv", "C/Casino/c.mkv"}, "C/Cars (2006).mkv,C/Casino"},
		{"two loose files are both offered", []string{"C/Cars (2006).mkv", "C/Coco (2017).mkv"}, "C/Cars (2006).mkv,C/Coco (2017).mkv"},
		{"release name as a loose file", []string{"A/Alien.1979.1080p.BluRay.x264-GRP.mkv"}, "A/Alien.1979.1080p.BluRay.x264-GRP.mkv"},
		{"trailer and sample are not offered", []string{"A/Alien/a.mkv", "A/trailer.mkv", "A/Arrival (2016) sample.mkv"}, "A/Alien"},
		{"one-letter movie as a file keeps its folder", []string{"M/M (1931).mkv"}, "M"},
		{"one-digit movie as a file keeps its folder", []string{"9/9 (2009).mkv"}, "9"},
		{"one-letter movie folder with a year", []string{"M (1931)/m.mkv"}, "M (1931)"},
		{"one-letter movie with only extras", []string{"M/m.mkv", "M/Extras/x.mkv"}, "M"},
		{"one-letter movie with only discs", []string{"Z/Disc 1/a.mkv", "Z/Disc 2/b.mkv"}, "Z"},
		{"empty letter folder", []string{"Q/readme.txt"}, "Q"},
		{"normal movie folder", []string{"Heat (1995)/heat.mkv"}, "Heat (1995)"},
		{"two-letter folder is a movie", []string{"AB/ab.mkv"}, "AB"},
		{"genre folder with one undated movie is unchanged", []string{"Drama/Amour/a.mkv"}, "Drama"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for _, f := range c.files {
				p := filepath.Join(root, filepath.FromSlash(f))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			ents, _ := os.ReadDir(root)
			got := movieFolders(root, ents)
			if s := strings.Join(got, ","); s != c.want {
				t.Fatalf("got %q, want %q", s, c.want)
			}
		})
	}
}

// The reporter's layout end to end: a scan offers the movies inside letter
// folders, never the letter folder; a loose movie in one is brought in as a
// file; and a letter folder chosen by hand is refused (#1351).
func TestPlanAdoptLetterFolders(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	writeFile(t, filepath.Join(lf.Path, "D", "Dune - Part Two", "Feature", "dune.mkv"), "dune")
	writeFile(t, filepath.Join(lf.Path, "H", "Heat (1995).mkv"), "heat")
	writeFile(t, filepath.Join(lf.Path, "E", "Empty Movie (2001)", "e.mkv"), "e")
	p, err := PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"D/Dune - Part Two", "E/Empty Movie (2001)", "H/Heat (1995).mkv"}
	if got := folderNames(p); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("folders %q\nwant %q", got, want)
	}
	if c := byFolder(p)["H/Heat (1995).mkv"]; c.Match == nil || c.Match.TMDB != "949" {
		t.Fatalf("heat %+v", c)
	}
	svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
	r, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "H/Heat (1995).mkv", TMDB: "949"}}, domain.System)
	if err != nil || r[0].Error != "" || r[0].TitleID == 0 {
		t.Fatalf("adopt loose %+v %v", r, err)
	}
	r, err = svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "D", TMDB: "949"}}, domain.System)
	if err != nil || !strings.Contains(r[0].Error, "groups movies") {
		t.Fatalf("letter folder chosen by hand %+v %v", r, err)
	}
	p, err = PlanAdopt(ctx, s.Read(), adoptTMDB, lf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["H/Heat (1995).mkv"]; c.Status != "in_library" {
		t.Fatalf("heat after adopt %+v", c)
	}
	// A rescan keeps the other movies in the letter folder out.
	writeFile(t, filepath.Join(lf.Path, "H", "Hook (1991).mkv"), "hook")
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	fs, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "")
	if err != nil || len(fs) != 1 {
		t.Fatalf("rescan claimed other movies: %+v %v", fs, err)
	}
}

// Loose movies in a letter folder are offered one by one, so they are not
// also sent to Tidy my folders.
func TestLetterFolderLooseFilesNotTidied(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "C", "Cars (2006).mkv"), "c")
	writeFile(t, filepath.Join(root, "C", "Coco (2017).mkv"), "o")
	writeFile(t, filepath.Join(root, "Drama", "Amour (2012).mkv"), "a")
	writeFile(t, filepath.Join(root, "Drama", "Heat (1995).mkv"), "h")
	ents, _ := os.ReadDir(root)
	out, loose := movieFoldersLoose(root, ents)
	if fmt.Sprint(out) != "[C/Cars (2006).mkv C/Coco (2017).mkv]" || fmt.Sprint(loose) != "[Drama]" {
		t.Fatalf("out %q loose %q", out, loose)
	}
}
