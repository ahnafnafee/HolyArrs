package library

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// With delete at once on, a deleted File and the subtitle beside it leave the
// disk, nothing waits in Recently deleted, and a found file is still kept.
func TestDeleteAtOnceSkipsHolding(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	rules := importer.DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	sub := "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p BluRay.en.srt"
	if err := os.WriteFile(filepath.Join(lf.Path, filepath.FromSlash(sub)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, false, domain.System)
	if err != nil || !plan.DeleteAtOnce || !onDisk(lf, fs[0].RelativePath) {
		t.Fatalf("preview %v %+v", err, plan)
	}
	plan, err = svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil || len(plan.Held) != 2 {
		t.Fatalf("%v %+v", err, plan)
	}
	for _, h := range plan.Held {
		if onDisk(lf, h.Path) || onDisk(lf, h.To) {
			t.Fatalf("still on disk: %+v", h)
		}
		for _, m := range h.Subtitles {
			if onDisk(lf, m.From) || onDisk(lf, m.To) {
				t.Fatalf("subtitle still on disk: %+v", m)
			}
		}
		if f := fileRow(t, s, h.FileID); f.State != "gone" {
			t.Fatalf("row %+v", f)
		}
	}
	if onDisk(lf, sub) || !onDisk(lf, fs[2].RelativePath) {
		t.Fatal("subtitle stayed or found file went")
	}
	if held, err := svc.HeldFiles(ctx, 0); err != nil || len(held) != 0 {
		t.Fatalf("held %v %+v", err, held)
	}
	if n, err := svc.HeldCount(ctx, 0); err != nil || n != 0 {
		t.Fatalf("count %d %v", n, err)
	}
}

// An acknowledged protected copy goes too; one not acknowledged stays.
func TestDeleteAtOnceKeepsProtectedUntilAcknowledged(t *testing.T) {
	svc, s, lf, id, fs := deleteWorld(t)
	ctx := context.Background()
	rules := importer.DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET protected = 1 WHERE id = ?", fs[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err == nil || !onDisk(lf, fs[0].RelativePath) {
		t.Fatalf("protected copy was not kept: %v", err)
	}
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true, AcknowledgeProtection: true}, true, domain.System); err != nil || onDisk(lf, fs[0].RelativePath) {
		t.Fatalf("acknowledged copy stayed: %v", err)
	}
}

func TestDeleteAtOnceDoesNotTouchHoldingOrCopy(t *testing.T) {
	pl, pr, pc := linkFile, renameFile, copyFile
	linkFile = func(string, string) error {
		t.Fatal("linkFile called with DeleteAtOnce")
		return nil
	}
	renameFile = func(string, string) error {
		t.Fatal("renameFile called with DeleteAtOnce")
		return nil
	}
	copyFile = func(string, string) error {
		t.Fatal("copyFile called with DeleteAtOnce")
		return nil
	}
	t.Cleanup(func() { linkFile, renameFile, copyFile = pl, pr, pc })

	svc, s, lf, id, _ := deleteWorld(t)
	ctx := context.Background()
	rules := importer.DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	sub := "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p BluRay.en.srt"
	if err := os.WriteFile(filepath.Join(lf.Path, filepath.FromSlash(sub)), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil || len(plan.Held) != 2 {
		t.Fatalf("Remove: %v %+v", err, plan)
	}
	if _, err := os.Lstat(filepath.Join(lf.Path, importer.HoldingDir)); !os.IsNotExist(err) {
		t.Fatalf("holding dir created: %v", err)
	}
	for _, h := range plan.Held {
		if onDisk(lf, h.Path) {
			t.Fatalf("file still on disk: %s", h.Path)
		}
		f := fileRow(t, s, h.FileID)
		if f.State != "gone" || !strings.HasPrefix(f.RelativePath, importer.GoneDir+"/") {
			t.Fatalf("unexpected row: %+v", f)
		}
	}
	if onDisk(lf, sub) {
		t.Fatalf("beside subtitle still on disk: %s", sub)
	}
	if held, err := svc.HeldFiles(ctx, 0); err != nil || len(held) != 0 {
		t.Fatalf("held %v %+v", err, held)
	}
	if n, err := svc.HeldCount(ctx, 0); err != nil || n != 0 {
		t.Fatalf("count %d %v", n, err)
	}
}

// A delete that fails part way leaves the failed File and every File after it
// on disk and in the Library; only the ones already removed are gone.
func TestDeleteAtOnceFailureKeepsTheRest(t *testing.T) {
	svc, s, lf, id, _ := deleteWorld(t)
	ctx := context.Background()
	rules := importer.DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(ctx, s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	preview, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, false, domain.System)
	if err != nil || len(preview.Held) != 2 {
		t.Fatalf("preview %v %+v", err, preview)
	}
	calls := 0
	pd := deleteHeld
	deleteHeld = func(root, rel string) error {
		calls++
		if calls == 2 {
			return errors.New("disk said no")
		}
		return pd(root, rel)
	}
	t.Cleanup(func() { deleteHeld = pd })
	if _, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System); err == nil || !strings.Contains(err.Error(), "disk said no") {
		t.Fatalf("want the disk error, got %v", err)
	}
	first, second := preview.Held[0], preview.Held[1]
	if onDisk(lf, first.Path) || fileRow(t, s, first.FileID).State != "gone" {
		t.Fatalf("first file not deleted: %+v", fileRow(t, s, first.FileID))
	}
	if f := fileRow(t, s, second.FileID); !onDisk(lf, second.Path) || f.State != "present" || f.RelativePath != second.Path {
		t.Fatalf("failed file not kept: on disk %v, row %+v", onDisk(lf, second.Path), f)
	}
	if _, err := os.Lstat(filepath.Join(lf.Path, importer.HoldingDir)); !os.IsNotExist(err) {
		t.Fatalf("holding dir created: %v", err)
	}
}
