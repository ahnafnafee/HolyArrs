package migrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A Radarr movie whose only copy is an .iso in a look-only folder comes over
// with that file, as a disc image, whatever quality Radarr recorded.
func TestMoveBringsADiscImage(t *testing.T) {
	const image = "The Matrix (1999).iso"
	for _, c := range []struct{ name, recorded, want string }{
		{"no quality", "", "disc_image"},
		{"BR-DISK", "BR-DISK", "disc_image"},
		{"DVD", "DVD", "dvd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
				radarr.Titles[0].Files = []TitleFile{{Name: image, Quality: c.recorded}}
			})
			if err := os.Rename(l.file, filepath.Join(filepath.Dir(l.file), image)); err != nil {
				t.Fatal(err)
			}
			lookOnlyFolder(t, l, l.movies)
			if mv := l.move(t, Choices{}); mv.Report == nil {
				t.Fatalf("move %+v", mv)
			}
			wantImage(t, l, c.want)
		})
	}
}

// Radarr's folder is not on this server, but the look-only one here holds
// the movie as an image: it is used where it is.
func TestMoveFindsADiscImageHere(t *testing.T) {
	l := newMoveLabWith(t, nil)
	if err := os.RemoveAll(l.movies); err != nil {
		t.Fatal(err)
	}
	here := filepath.Join(t.TempDir(), "look")
	dir := filepath.Join(here, "The Matrix (1999)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Matrix.iso"), []byte("disc"), 0o644); err != nil {
		t.Fatal(err)
	}
	lookOnlyFolder(t, l, here)
	mv := l.move(t, Choices{})
	if mv.Report == nil {
		t.Fatalf("move %+v", mv)
	}
	if line := lineOf(t, mv.Report, "title:movie:tmdb:603"); line.Attention == AttnUnreachable {
		t.Fatalf("reported as without files: %+v", line)
	}
	wantImage(t, l, "disc_image")
}

func lookOnlyFolder(t *testing.T, l *moveLab, dir string) {
	t.Helper()
	if _, err := library.AddFolder(context.Background(), l.st, library.FolderInput{Path: dir, Kind: "movie", Label: "Look", LookOnly: true}, nil, domain.System); err != nil {
		t.Fatal(err)
	}
}

func wantImage(t *testing.T, l *moveLab, source string) {
	t.Helper()
	if n := l.count(t, `SELECT count(*) FROM slots s JOIN files f ON f.id = s.file_id WHERE f.state = 'present'
		AND f.relative_path LIKE '%.iso' AND json_extract(f.quality, '$.source') = ?`, source); n != 1 {
		t.Fatalf("%d images linked as %s, want 1", n, source)
	}
}
