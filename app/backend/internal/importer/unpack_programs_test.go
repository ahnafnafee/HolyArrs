package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func zipBytes(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, n := range names {
		f, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(video); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// putFiles makes files the whole content of a download.
func putFiles(t *testing.T, s *database.Store, dl string, dlID int64, files map[string][]byte) {
	t.Helper()
	var seen []domain.SeenFile
	for _, name := range slices.Sorted(maps.Keys(files)) {
		p := filepath.Join(dl, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, files[name], 0o644); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, domain.SeenFile{Name: name, Size: int64(len(files[name])), Progress: 1})
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var d domain.Download
		if err := database.Get(context.Background(), tx, "downloads", dlID, &d); err != nil {
			return err
		}
		d.FilesSeen = seen
		return database.Update(tx, "downloads", &d, domain.System)
	}); err != nil {
		t.Fatal(err)
	}
}

// shown runs an import whose OnUnpacked answers ends, and returns the names it
// was shown (nil when it was not asked) and the error of the import.
func shown(t *testing.T, s *database.Store, dl string, dlID int64, ends bool) ([]string, error) {
	t.Helper()
	fakeDisk(t, 10<<30)
	var names []string
	im := &Importer{Store: s, OnUnpacked: func(_ context.Context, id int64, held []domain.SeenFile, _ int64, drop func()) bool {
		if id != dlID {
			t.Errorf("asked about download %d, want %d", id, dlID)
		}
		for _, f := range held {
			names = append(names, f.Name)
		}
		if ends {
			drop()
			noLeftovers(t, dl)
		}
		return ends
	}}
	_, err := im.Import(context.Background(), dlID, false, domain.System)
	noLeftovers(t, dl)
	slices.Sort(names)
	return names, err
}

// Every archive kind that holds no media is shown, for a movie, a season pack
// and an album alike, and an ended download leaves no import behind.
func TestArchivesWithoutMediaAreShown(t *testing.T) {
	exe := "setup.exe"
	both := []string{"core.dll", "setup.exe"}
	kinds := map[string]struct {
		files map[string][]byte
		want  []string
	}{
		"zip":        {map[string][]byte{"other show.zip": zipBytes(t, "app/core.dll", "app/setup.exe")}, both},
		"nested":     {map[string][]byte{"Rel/disc/app/x.zip": zipBytes(t, "app/core.dll", "app/setup.exe")}, both},
		"rar":        {map[string][]byte{"Rel/x.rar": rar4(exe, video, len(video), false, false, false, false)}, []string{exe}},
		"rar parts":  {map[string][]byte{"Rel/x.rar": rar4(exe, video[:1500], len(video), false, true, false, true), "Rel/x.r00": rar4(exe, video[1500:], len(video), true, false, false, false)}, []string{exe}},
		"7z":         {map[string][]byte{"Rel/x.7z": edgeFile(t, "archive", "testdata", "programs.7z")}, both},
		"7z parts":   {map[string][]byte{"Rel/x.7z.001": edgeFile(t, "archive", "testdata", "programs-parts.7z.001"), "Rel/x.7z.002": edgeFile(t, "archive", "testdata", "programs-parts.7z.002")}, both},
		"and sample": {map[string][]byte{"Rel/x.zip": zipBytes(t, "app/core.dll", "app/setup.exe"), "Rel/Sample/sample.mkv": video}, both},
	}
	worlds := map[string]func(t *testing.T) (*database.Store, string, int64){
		"movie": func(t *testing.T) (*database.Store, string, int64) { w := setup(t); return w.s, w.dl, w.dlID },
		"show": func(t *testing.T) (*database.Store, string, int64) {
			w := showSetup(t, []int{1, 2, 3})
			return w.s, w.dl, w.dlID
		},
		"music": func(t *testing.T) (*database.Store, string, int64) { w := albumSetup(t, 1); return w.s, w.dl, w.dlID },
	}
	for wn, world := range worlds {
		for kn, k := range kinds {
			t.Run(wn+" "+kn, func(t *testing.T) {
				s, dl, id := world(t)
				putFiles(t, s, dl, id, k.files)
				got, err := shown(t, s, dl, id, true)
				if !errors.Is(err, ErrProgramsOnly) || !slices.Equal(got, k.want) {
					t.Fatalf("shown %v, want %v; import said %v", got, k.want, err)
				}
				var n int
				if err := s.Read().QueryRow("SELECT count(*) FROM imports").Scan(&n); err != nil || n != 0 {
					t.Fatalf("%d imports recorded, %v", n, err)
				}
			})
		}
	}
}

// A download that holds, or may hold, media is imported as before and never shown.
func TestArchivesBesideMediaAreNotShown(t *testing.T) {
	for name, files := range map[string]map[string][]byte{
		"media in the archive": {"Rel/x.zip": zipBytes(t, relName+".mkv", "setup.exe")},
		"loose media":          {"Rel/" + relName + ".mkv": video, "Rel/x.zip": zipBytes(t, "setup.exe")},
		"an unopened archive":  {"Rel/x.rar": rar4("setup.exe", video, len(video), false, false, false, false), "Rel/y.zip": zipBytes(t, relName+".mkv")},
		"a damaged archive":    {"Rel/x.zip": append([]byte("PK\x03\x04"), video...)},
	} {
		t.Run(name, func(t *testing.T) {
			w := setup(t)
			putFiles(t, w.s, w.dl, w.dlID, files)
			if got, err := shown(t, w.s, w.dl, w.dlID, true); err != nil || got != nil {
				t.Fatalf("shown %v, import said %v", got, err)
			}
		})
	}
}

// A loose file that could be the video under a name not known here, or an
// archive that was not opened, keeps the download even beside a program archive.
func TestLooseFilesThatMayBeTheVideoAreNotShown(t *testing.T) {
	big, half := make([]byte, mediafiles.MinVideo), make([]byte, mediafiles.MinVideo/2)
	for name, files := range map[string]map[string][]byte{
		"split video":       {"Rel/film.mkv.001": half, "Rel/film.mkv.002": half},
		"divx":              {"Rel/film.divx": big},
		"ogm":               {"Rel/film.ogm": big},
		"flv":               {"Rel/film.flv": big},
		"disc image":        {"Rel/film.bin": big, "Rel/film.cue": []byte("x")},
		"zipx":              {"Rel/film.zipx": big},
		"cab":               {"Rel/film.cab": big},
		"ace":               {"Rel/film.ace": big},
		"called a sample":   {"Rel/Free.Sample.2012.1080p.WEB.H264-LAB.mkv": big},
		"a sample folder":   {"Rel/Sample/film.mkv": big},
		"a track":           {"Rel/01 - Free Sample.flac": []byte("x")},
		"no first 7z part":  {"Rel/film.7z.002": []byte("x")},
		"no first rar part": {"Rel/film.part02.rar": []byte("x")},
		"a gap in a 7z set": {"Rel/x.7z.001": edgeFile(t, "archive", "testdata", "programs-parts.7z.001"), "Rel/x.7z.002": edgeFile(t, "archive", "testdata", "programs-parts.7z.002"), "Rel/x.7z.004": []byte("x")},
	} {
		t.Run(name, func(t *testing.T) {
			w := setup(t)
			files["Rel/x.zip"] = zipBytes(t, "setup.exe")
			putFiles(t, w.s, w.dl, w.dlID, files)
			if got, err := shown(t, w.s, w.dl, w.dlID, true); errors.Is(err, ErrProgramsOnly) || got != nil {
				t.Fatalf("shown %v, import said %v", got, err)
			}
			for f := range files {
				if _, err := os.Stat(filepath.Join(w.dl, filepath.FromSlash(f))); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// Some Downloaders list a file with no size: the file on disk tells it.
func TestLooseFileListedWithNoSizeIsMeasured(t *testing.T) {
	w := setup(t)
	putFiles(t, w.s, w.dl, w.dlID, map[string][]byte{"Rel/film.divx": make([]byte, mediafiles.MinVideo), "Rel/x.zip": zipBytes(t, "setup.exe")})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = json_set(files_seen, '$[0].size', 0) WHERE id = ?", w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := shown(t, w.s, w.dl, w.dlID, true); err != nil || got != nil {
		t.Fatalf("shown %v, import said %v", got, err)
	}
}

// An archive inside the archive is not opened, so however small it keeps the
// download: it may hold the album or the movie.
func TestArchiveInsideTheArchiveIsNotShown(t *testing.T) {
	album := func(t *testing.T) (*database.Store, string, int64) { w := albumSetup(t, 1); return w.s, w.dl, w.dlID }
	movie := func(t *testing.T) (*database.Store, string, int64) { w := setup(t); return w.s, w.dl, w.dlID }
	for name, tc := range map[string]struct {
		world func(t *testing.T) (*database.Store, string, int64)
		inner string
		data  []byte
	}{
		"an album in a zip": {album, "album.zip", zipBytes(t, "01 - One.mp3", "02 - Two.mp3")},
		"a movie in a rar":  {movie, "film.rar", rar4(relName+".mkv", video, len(video), false, false, false, false)},
		"zipx":              {movie, "film.zipx", video},
		"cab":               {movie, "film.cab", video},
		"ace":               {movie, "film.ace", video},
		"split file":        {movie, "film.mkv.001", video},
		"split zip":         {movie, "film.z01", video},
	} {
		t.Run(name, func(t *testing.T) {
			s, dl, id := tc.world(t)
			var buf bytes.Buffer
			z := zip.NewWriter(&buf)
			for n, b := range map[string][]byte{"setup.exe": video, tc.inner: tc.data} {
				f, err := z.Create(n)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Write(b); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			putFiles(t, s, dl, id, map[string][]byte{"Rel/a.zip": buf.Bytes()})
			if got, err := shown(t, s, dl, id, true); errors.Is(err, ErrProgramsOnly) || got != nil {
				t.Fatalf("shown %v, import said %v", got, err)
			}
		})
	}
}

// When the answer is no, the import goes on with the unpacked files as before.
func TestArchivesShownAndKeptGoOnAsBefore(t *testing.T) {
	w := setup(t)
	putFiles(t, w.s, w.dl, w.dlID, map[string][]byte{"Rel/x.zip": zipBytes(t, "readme.txt")})
	got, err := shown(t, w.s, w.dl, w.dlID, false)
	if err != nil || !slices.Equal(got, []string{"readme.txt"}) {
		t.Fatalf("shown %v, import said %v", got, err)
	}
	var state, reason string
	if err := w.s.Read().QueryRow("SELECT state, last_reason FROM slots WHERE id = ?", w.slotID).Scan(&state, &reason); err != nil || state != "needs_a_decision" || reason != noMovieWhy {
		t.Fatalf("slot %s %q %v", state, reason, err)
	}
}
