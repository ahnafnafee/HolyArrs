package importer_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const oldSize = 100 // of the old copy; the better one is bigger

func cutSQL(t *testing.T, s *database.Store, q string, args ...any) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
		t.Fatal(err)
	}
}

// oldCopy says where the old copy is: "back" at its place, "held" or "lost".
func oldCopy(t *testing.T, c importer.CutOff) string {
	t.Helper()
	if fi, err := os.Stat(filepath.Join(c.Lib, filepath.FromSlash(c.OldRel))); err == nil && fi.Size() == oldSize {
		return "back"
	}
	at := "lost"
	_ = filepath.WalkDir(filepath.Join(c.Lib, importer.HoldingDir), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil && fi.Size() == oldSize {
				at = "held"
			}
		}
		return nil
	})
	return at
}

func removedTitle(t *testing.T, c importer.CutOff) (id int64) {
	t.Helper()
	if err := c.Store.Read().QueryRow("SELECT title_id FROM versions WHERE id = ?", c.VersionID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// #3302: a real upgrade is cut off and the movie is removed with its files kept
// before the next try. After the clean-up the old copy is still there:
// at its place, or in Recently deleted, which can restore it.
func TestCutOffUpgradeThenRemoved(t *testing.T) {
	folder := func(c importer.CutOff) string {
		return filepath.Dir(filepath.Join(c.Lib, filepath.FromSlash(c.OldRel)))
	}
	remove := func(t *testing.T, c importer.CutOff, svc *library.Service) {
		t.Helper()
		if _, err := svc.Remove(context.Background(), removedTitle(t, c), library.RemoveChoice{}, true, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, stage, want string
		sameName          bool
		remove            func(*testing.T, importer.CutOff, *library.Service)
	}{
		{"before the new copy", "held", "back", true, remove},
		{"after the new copy, same name", "placed", "held", true, remove},
		{"after the new copy, another name", "held_late", "back", false, remove},
		{"after the new copy and a rescan", "placed", "held", true, func(t *testing.T, c importer.CutOff, svc *library.Service) {
			// What a rescan does once it has read the new copy's header.
			cutSQL(t, c.Store, "UPDATE files SET size = 2048")
			remove(t, c, svc)
		}},
		{"removed by an older version after the new copy", "placed", "held", true, func(t *testing.T, c importer.CutOff, _ *library.Service) {
			cutSQL(t, c.Store, "UPDATE files SET size = 2048")
			cutSQL(t, c.Store, "UPDATE titles SET state = 'removed'")
		}},
		{"its folder was deleted by hand", "held", "held", true, func(t *testing.T, c importer.CutOff, svc *library.Service) {
			if err := os.RemoveAll(folder(c)); err != nil {
				t.Fatal(err)
			}
			remove(t, c, svc)
			if _, err := os.Stat(folder(c)); err == nil {
				t.Error("the folder somebody deleted is there again")
			}
		}},
		{"the drive was away", "held", "held", true, func(t *testing.T, c importer.CutOff, svc *library.Service) {
			if err := os.Rename(c.Lib, c.Lib+".away"); err != nil {
				t.Fatal(err)
			}
			remove(t, c, svc)
			if err := os.Rename(c.Lib+".away", c.Lib); err != nil {
				t.Fatal(err)
			}
		}},
		{"removed by an older version", "held", "held", true, func(t *testing.T, c importer.CutOff, _ *library.Service) {
			cutSQL(t, c.Store, "UPDATE titles SET state = 'removed'")
			cutSQL(t, c.Store, "UPDATE slots SET state = 'removed', active_download_id = NULL")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			w := importer.CutOffUpgrade(t, c.sameName, c.stage)
			writeSome(t, filepath.Join(w.Lib, "Another Movie (2001)", "a.mkv")) // the drive is plainly there
			longAgo(t, w)
			svc := &library.Service{Store: w.Store}
			c.remove(t, w, svc)
			for range 2 {
				if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if got := oldCopy(t, w); got != c.want {
				t.Fatalf("the old copy is %s, want %s", got, c.want)
			}
			if c.want != "held" {
				return
			}
			hs, err := svc.HeldFiles(ctx, 0)
			if err != nil || len(hs) != 1 || hs[0].ID != w.OldID || hs[0].Size != oldSize || hs[0].ExpiresAt != nil {
				t.Fatalf("Recently deleted: %+v, %v", hs, err)
			}
			res, back, err := svc.RestoreHeld(ctx, []int64{w.OldID}, library.RestoreBoth, domain.System)
			if err != nil || len(res) != 1 || res[0].Result != "restored" || len(back) != 1 {
				t.Fatalf("restore: %+v %v %v", res, back, err)
			}
			var f mediafiles.File
			if err := database.Get(ctx, w.Store.Read(), "files", w.OldID, &f); err != nil || f.State != "present" || strings.HasPrefix(f.RelativePath, importer.HoldingDir) {
				t.Fatalf("row %s %s, %v", f.State, f.RelativePath, err)
			}
		})
	}
}

// longAgo makes the day the old copy waits in one that the clean-up empties.
func longAgo(t *testing.T, c importer.CutOff) {
	t.Helper()
	hold := filepath.Join(c.Lib, importer.HoldingDir)
	if err := os.Rename(filepath.Join(hold, time.Now().UTC().Format("2006-01-02")), filepath.Join(hold, "2020-01-02")); err != nil {
		t.Fatal(err)
	}
}

func writeSome(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The drive is away while the movie goes with its files: HolyArrs can't delete
// them, so it keeps and lists the old copy rather than let it go unseen.
func TestCutOffUpgradeThenDeletedWithTheDriveAway(t *testing.T) {
	ctx := context.Background()
	w := importer.CutOffUpgrade(t, true, "held")
	writeSome(t, filepath.Join(w.Lib, "Another Movie (2001)", "a.mkv"))
	longAgo(t, w)
	if err := os.Rename(w.Lib, w.Lib+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.Lib, 0o755); err != nil { // the empty folder under the share
		t.Fatal(err)
	}
	svc := &library.Service{Store: w.Store}
	if _, err := svc.Remove(ctx, removedTitle(t, w), library.RemoveChoice{DeleteFiles: true}, true, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(w.Lib), os.Rename(w.Lib+".away", w.Lib)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	if hs, err := svc.HeldFiles(ctx, 0); err != nil || len(hs) != 1 || oldCopy(t, w) != "held" {
		t.Fatalf("copy %s, Recently deleted %+v, %v", oldCopy(t, w), hs, err)
	}
}

// A Version that can't be removed for another reason is left alone too.
func TestCutOffUpgradeOfARefusedVersion(t *testing.T) {
	w := importer.CutOffUpgrade(t, true, "placed")
	writeSome(t, filepath.Join(w.Lib, "Another Movie (2001)", "a.mkv"))
	cutSQL(t, w.Store, "UPDATE slots SET state = 'in_library', active_download_id = NULL")
	cutSQL(t, w.Store, "DELETE FROM downloads")
	row := func() (s string) {
		_ = w.Store.Read().QueryRow("SELECT f.state || ' ' || f.relative_path || ' ' || s.state FROM files f JOIN slots s ON s.file_id = f.id WHERE f.id = ?", w.OldID).Scan(&s)
		return s
	}
	was := row()
	if err := library.RemoveVersionAsked(context.Background(), w.Store, removedTitle(t, w), w.VersionID, false, domain.System); err == nil {
		t.Fatal("the only Version was removed")
	}
	if was == "" || row() != was {
		t.Fatalf("refused, yet %q became %q", was, row())
	}
}

// A Version whose import still gets another try can't be removed. Being asked
// changes nothing, and that try finishes as if nobody had.
func TestCutOffUpgradeOfAVersionInUse(t *testing.T) {
	for _, stage := range []string{"held", "placed"} {
		t.Run(stage, func(t *testing.T) {
			ctx := context.Background()
			w := importer.CutOffUpgrade(t, true, stage)
			writeSome(t, filepath.Join(w.Lib, "Another Movie (2001)", "a.mkv"))
			title := removedTitle(t, w)
			cutSQL(t, w.Store, "UPDATE versions SET is_main = 0")
			cutSQL(t, w.Store, `INSERT INTO versions (title_id, label, pick_rules_id, library_folder_id, folder_name, is_main, audio_languages, created_at, created_by, updated_at, updated_by)
				SELECT title_id, 'Other', pick_rules_id, library_folder_id, 'Other', 1, audio_languages, created_at, created_by, updated_at, updated_by FROM versions`)
			row := func() (s string) {
				_ = w.Store.Read().QueryRow("SELECT state || ' ' || relative_path FROM files WHERE id = ?", w.OldID).Scan(&s)
				return s
			}
			was, at := row(), oldCopy(t, w)
			err := library.RemoveVersionAsked(ctx, w.Store, title, w.VersionID, false, domain.System)
			if err == nil {
				t.Fatal("removed while an import is on its way")
			}
			if row() != was || oldCopy(t, w) != at {
				t.Errorf("refused (%v), yet %q became %q, copy %s became %s", err, was, row(), at, oldCopy(t, w))
			}
			imp, err := (&importer.Importer{Store: w.Store}).Import(ctx, w.DownloadID, false, domain.System)
			if err != nil || imp.State != "done" {
				t.Fatalf("next try: %+v, %v", imp, err)
			}
			if oldCopy(t, w) != "held" {
				t.Errorf("after the next try the old copy is %s", oldCopy(t, w))
			}
		})
	}
}

// The same for an episode and a track: put back, listed, and listed when the
// drive was away.
func TestCutOffEpisodeOrTrackThenRemoved(t *testing.T) {
	for kind, cut := range map[string]func(*testing.T, string) importer.CutOff{"episode": importer.CutOffEpisode, "track": importer.CutOffTrack} {
		for _, c := range []struct {
			name, stage, want string
			away              bool
		}{{"before the new copy", "held", "back", false}, {"after the new copy", "placed", "held", false}, {"the drive was away", "held", "held", true}} {
			t.Run(kind+", "+c.name, func(t *testing.T) {
				ctx := context.Background()
				w := cut(t, c.stage)
				writeSome(t, filepath.Join(w.Lib, "Another", "a.mkv"))
				longAgo(t, w)
				if c.away {
					if err := os.Rename(w.Lib, w.Lib+".away"); err != nil {
						t.Fatal(err)
					}
				}
				svc := &library.Service{Store: w.Store}
				if _, err := svc.Remove(ctx, removedTitle(t, w), library.RemoveChoice{}, true, domain.System); err != nil {
					t.Fatal(err)
				}
				if c.away {
					if err := os.Rename(w.Lib+".away", w.Lib); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := svc.CleanHolding(ctx, domain.System); err != nil {
					t.Fatal(err)
				}
				if got := oldCopy(t, w); got != c.want {
					t.Fatalf("the old copy is %s, want %s", got, c.want)
				}
				if hs, err := svc.HeldFiles(ctx, 0); err != nil || (len(hs) == 1) != (c.want == "held") {
					t.Fatalf("Recently deleted: %+v, %v", hs, err)
				}
			})
		}
	}
}
