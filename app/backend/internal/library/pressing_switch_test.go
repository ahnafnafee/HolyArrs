package library

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// shortFolder is an album whose usual Pressing has four tracks and another
// three, in a folder with tracks 1, 2 and 4: the import picks the three-track
// Pressing by the file count.
var shortFolder = []string{"01 - Song m1.mp3", "02 - Song m2.mp3", "04 - Song m4.mp3"}

func shortPressings(fm *fakeMusic, group string) {
	four := metadata.Pressing{MBID: group + "-4", Name: "Middle", Status: "official", Date: "2018", Formats: []string{"CD"}, Tracks: tracks("mid", "m1", "m2", "m3", "m4")}
	other, three := four, four
	other.MBID, other.Country = group+"-4b", "GB"
	three.MBID, three.Country, three.Tracks = group+"-3", "XW", four.Tracks[:3]
	fm.pressings[group] = []metadata.Pressing{four, other, three}
}

// filesUnder is every file below dir, by path from it.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	out := []string{}
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.HasPrefix(d.Name(), ".holyarrs-folder-") {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

type shortImport struct {
	svc *Service
	s   *database.Store
	lf  mediafiles.LibraryFolder
	id  int64
	a   *MusicAdoption
}

// scannedShortImport stops an import after the artist and its albums are in,
// with the folder scan that runs beside it already through.
func scannedShortImport(t *testing.T) shortImport {
	t.Helper()
	svc, s, fm, lf := musicService(t)
	shortPressings(fm, rgMid)
	for _, f := range shortFolder {
		writeFile(t, filepath.Join(lf.Path, "Lab Band", "Middle (2018)", f), "audio "+f)
	}
	ctx := context.Background()
	a := &MusicAdoption{FolderName: "Lab Band"}
	id, _, err := svc.AddArtist(ctx, "mbid:"+labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import", Adopt: a}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	if n := raceString(t, s, "SELECT count(*) FROM slots WHERE file_id IS NOT NULL"); n != "3" {
		t.Fatalf("the scan linked %s files, so the test proves nothing", n)
	}
	return shortImport{svc, s, lf, id, a}
}

func (i shortImport) run(t *testing.T) {
	t.Helper()
	if err := i.svc.adoptAlbums(context.Background(), i.lf, i.id, i.a, domain.System); err != nil {
		t.Fatal(err)
	}
}

// untouched checks that every file is where it was.
func (i shortImport) untouched(t *testing.T) {
	t.Helper()
	want := []string{}
	for _, f := range shortFolder {
		want = append(want, "Lab Band/Middle (2018)/"+f)
	}
	if got := filesUnder(t, i.lf.Path); !slices.Equal(got, want) {
		t.Fatalf("files on disk: %q", got)
	}
}

func (i shortImport) fourth(t *testing.T) string {
	t.Helper()
	return raceString(t, i.s, `SELECT state || ' ' || origin || ' ' || slot_ids || ' ' || coalesce(leftover_reason, '') || ' ' || relative_path
		FROM files WHERE relative_path LIKE '%04 - Song m4.mp3'`)
}

func TestMusicImportNeverMovesAFileToSwitchPressing(t *testing.T) {
	for name, set := range map[string]func(t *testing.T, i shortImport){
		"holding folder": func(*testing.T, shortImport) {},
		"delete at once": func(t *testing.T, i shortImport) {
			rules, err := importer.ReadFileRules(context.Background(), i.s.Read())
			if err != nil {
				t.Fatal(err)
			}
			rules.DeleteAtOnce = true
			if err := importer.SaveFileRules(context.Background(), i.s, rules, domain.System); err != nil {
				t.Fatal(err)
			}
		},
		"hands off": func(t *testing.T, i shortImport) {
			if err := parts.SetHandsOff(context.Background(), i.s, nil, true, domain.System); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			i := scannedShortImport(t)
			set(t, i)
			i.run(t)
			i.untouched(t)
			if got := i.fourth(t); got != "present found [] "+importer.FoundNoTrack+" Lab Band/Middle (2018)/04 - Song m4.mp3" {
				t.Fatalf("track 4: %s", got)
			}
			if len(i.a.Unknown) != 1 || !strings.Contains(i.a.Unknown[0], "04 - Song m4.mp3") {
				t.Fatalf("left alone: %q", i.a.Unknown)
			}
			state := func() string {
				return raceString(t, i.s, `SELECT (SELECT group_concat(mbid) FROM pressings WHERE chosen = 1) || ' ' ||
					(SELECT count(*) FROM items WHERE kind = 'track') || ' ' || (SELECT count(*) FROM slots WHERE file_id IS NOT NULL) || ' ' ||
					(SELECT group_concat(relative_path || slot_ids || origin, ';') FROM files)`)
			}
			after := state()
			// Later scans and refreshes neither switch back nor move anything.
			for range 2 {
				if _, err := i.svc.RefreshArtist(context.Background(), i.id, domain.System, nil); err != nil {
					t.Fatal(err)
				}
				if _, err := i.svc.RescanTitle(context.Background(), i.id, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if got := state(); got != after {
				t.Fatalf("changed: %s, was %s", got, after)
			}
			i.untouched(t)
			// Choosing the usual Pressing by hand takes the file back.
			var part, usual int64
			if err := i.s.Read().QueryRow("SELECT part_id, id FROM pressings WHERE mbid = ?", rgMid+"-4").Scan(&part, &usual); err != nil {
				t.Fatal(err)
			}
			if _, err := i.svc.SetAlbum(context.Background(), part, nil, usual, domain.System); err != nil {
				t.Fatal(err)
			}
			if _, err := i.svc.RescanTitle(context.Background(), i.id, domain.System); err != nil {
				t.Fatal(err)
			}
			if n := raceString(t, i.s, "SELECT count(*) FROM slots WHERE file_id IS NOT NULL"); n != "3" {
				t.Fatalf("after choosing by hand: linked %s, %s", n, i.fourth(t))
			}
			i.untouched(t)
		})
	}
}

// A file HolyArrs downloaded, or a protected one, stays the file of its track.
func TestMusicImportKeepsAnOwnedFileLinked(t *testing.T) {
	for name, set := range map[string]string{"imported": "origin = 'imported'", "protected": "protected = 1"} {
		t.Run(name, func(t *testing.T) {
			i := scannedShortImport(t)
			raceExec(t, i.s, "UPDATE files SET "+set+" WHERE relative_path LIKE '%04 - Song m4.mp3'")
			i.run(t)
			i.untouched(t)
			if n := raceString(t, i.s, "SELECT count(*) FROM slots WHERE file_id IS NOT NULL"); n != "3" {
				t.Fatalf("linked %s", n)
			}
		})
	}
}

// Choosing a Pressing by hand still moves the files of the tracks it lacks.
func TestChoosingAPressingByHandStillHoldsItsFiles(t *testing.T) {
	i := scannedShortImport(t)
	var part, pressing int64
	if err := i.s.Read().QueryRow("SELECT part_id, id FROM pressings WHERE mbid = ?", rgMid+"-3").Scan(&part, &pressing); err != nil {
		t.Fatal(err)
	}
	if _, err := i.svc.SetAlbum(context.Background(), part, nil, pressing, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := i.fourth(t); !strings.HasPrefix(got, "gone ") || !strings.Contains(got, importer.HoldingDir+"/") {
		t.Fatalf("track 4: %s", got)
	}
}

// The import and the scan it queues run as real Jobs side by side.
func TestMusicImportJobsMoveNoFile(t *testing.T) {
	s := open(t)
	fm := labMusic()
	artist := fm.artists[labArtist]
	artist.Albums = nil
	want := []string{}
	for n := range 10 {
		group, name := fmt.Sprintf("30000000-0000-0000-0000-0000000000%02d", n), fmt.Sprintf("Record %d", n)
		artist.Albums = append(artist.Albums, metadata.Album{MBID: group, Name: name, PrimaryType: "album", ReleaseDate: "2018"})
		shortPressings(fm, group)
		for _, f := range shortFolder {
			want = append(want, "Lab Band/"+name+" (2018)/"+f)
		}
	}
	fm.artists[labArtist] = artist
	q := jobs.New(s, jobs.Options{Workers: 2, PollInterval: 5 * time.Millisecond, BaseBackoff: 10 * time.Millisecond})
	svc := &Service{Store: s, Queue: q, Artists: fm, Metadata: &metadata.Static{}, Now: func() time.Time { return now }}
	svc.Register(q)
	q.Handle(KindSearchSlot, func(context.Context, *jobs.Run) error { return nil })
	lf, err := AddFolder(context.Background(), s, FolderInput{Path: t.TempDir(), Kind: "music", Label: "Music"}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range want {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(f)), "audio "+f)
	}
	slices.Sort(want)
	if err := q.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	if _, err := svc.AdoptLater(context.Background(), lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + labArtist}}, false, domain.System); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(2 * time.Minute)
	for raceString(t, s, "SELECT count(*) FROM jobs WHERE state IN ('queued', 'running')") != "0" {
		if time.Now().After(end) {
			t.Fatal("the jobs did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if failed := raceString(t, s, "SELECT coalesce(group_concat(kind || ' ' || coalesce(error, '')), '') FROM jobs WHERE state != 'done'"); failed != "" {
		t.Fatalf("jobs: %s", failed)
	}
	got := filesUnder(t, lf.Path)
	moved := 0
	for _, f := range want {
		if !slices.Contains(got, f) {
			moved++
		}
	}
	t.Logf("moved %d of %d files; linked %s", moved, len(want), raceString(t, s, "SELECT count(*) FROM slots WHERE file_id IS NOT NULL"))
	if moved != 0 || !slices.Equal(got, want) {
		t.Fatalf("moved %d files: %q", moved, got)
	}
}
