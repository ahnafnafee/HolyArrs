package migrate

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestBigDatabaseCap: a database may be bigger than the cap for other files
// (a real Sonarr database with years of history passes 1 GiB), and a file
// that is not a database keeps the small cap.
func TestBigDatabaseCap(t *testing.T) {
	db := dbBytes(t, radarrDB()...)
	small := int64(len(db)) / 2
	lim := Limits{MaxFile: small, MaxDB: int64(len(db)) * 4}
	// Limits{MaxFile} alone caps databases too.
	if got := (Limits{MaxFile: 7}).orDefault().MaxDB; got != 7 {
		t.Fatalf("MaxFile alone left MaxDB at %d", got)
	}
	if DefaultLimits.MaxDB < 4<<30 || DefaultLimits.MaxFile > 1<<30 {
		t.Fatalf("defaults: db %d file %d", DefaultLimits.MaxDB, DefaultLimits.MaxFile)
	}
	for name, mk := range map[string]func(t *testing.T) string{
		"bare db": func(t *testing.T) string {
			p := filepath.Join(t.TempDir(), "radarr.db")
			if err := os.WriteFile(p, db, 0o600); err != nil {
				t.Fatal(err)
			}
			return p
		},
		"zip": func(t *testing.T) string {
			return zipWith(t, func(zw *zip.Writer) { entry(t, zw, &zip.FileHeader{Name: "radarr.db"}, db) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			src := file(Radarr, mk(t))
			src.Limits = lim
			if _, err := Read(context.Background(), src); err != nil {
				t.Fatalf("a database over the file cap was refused: %v", err)
			}
			src.Limits = Limits{MaxFile: small, MaxDB: small}
			if _, err := Read(context.Background(), src); !errors.Is(err, ErrTooBig) {
				t.Fatalf("over the database cap: %v", err)
			}
		})
	}
	// Other files keep the small cap.
	b := &backup{lim: lim.orDefault()}
	if b.capOf("config.xml") != small || b.capOf("radarr.db") != lim.MaxDB || b.capOf("db.sqlite3") != lim.MaxDB {
		t.Fatalf("caps: %d %d", b.capOf("config.xml"), b.capOf("radarr.db"))
	}
}

// TestBigDatabaseNeedsRoom: with too little free space in the temp folder
// the read says so in plain words, and leaves nothing behind.
func TestBigDatabaseNeedsRoom(t *testing.T) {
	old := freeSpace
	defer func() { freeSpace = old }()
	freeSpace = func(string) int64 { return 1 << 20 }
	p := filepath.Join(t.TempDir(), "radarr.db")
	if err := os.WriteFile(p, dbBytes(t, radarrDB()...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(context.Background(), file(Radarr, p)); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("got %v", err)
	}
	zp := zipWith(t, func(zw *zip.Writer) { entry(t, zw, &zip.FileHeader{Name: "radarr.db"}, dbBytes(t, radarrDB()...)) })
	if _, err := Read(context.Background(), file(Radarr, zp)); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("zip: %v", err)
	}
	freeSpace = func(string) int64 { return -1 } // unknown: carry on
	if _, err := Read(context.Background(), file(Radarr, p)); err != nil {
		t.Fatalf("unknown free space: %v", err)
	}
}

// TestSweepTemp: copies a stop left behind are removed once old; fresh ones
// (a read still running) and other folders stay.
func TestSweepTemp(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	mk := func(name string, age time.Duration) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(p, "radarr.db"), []byte("x"), 0o600)
		_ = os.Chtimes(filepath.Join(p, "radarr.db"), now.Add(-age), now.Add(-age))
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldMove, oldUp := mk("holyarrs-move-1", 7*time.Hour), mk("holyarrs-upload-2", 7*time.Hour)
	fresh, other := mk("holyarrs-move-3", time.Minute), mk("someone-else", 9*time.Hour)
	// An old folder whose file is still being written stays.
	busy := mk("holyarrs-upload-4", 8*time.Hour)
	_ = os.Chtimes(filepath.Join(busy, "radarr.db"), now, now)
	SweepTemp(dir, now)
	for _, p := range []string{oldMove, oldUp} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s left", p)
		}
	}
	for _, p := range []string{fresh, other, busy} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", p)
		}
	}
}
