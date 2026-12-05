package subtitles

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A File that is gone, missing from disk or tied to no slot is skipped by a
// search (not a main video) and keeps no retry time, so its due wish would
// come first in every batch and push present Files out. Batches leave it out.
func TestDueFiles_LeavesOutFilesNotPresent(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	s := &Service{Store: f.st}
	wishAll(t, f, Want{Language: "es"})
	for _, id := range []int64{f.movieFile, f.ep1File, f.ep2File} {
		if _, err := s.Look(ctx, id, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	due, err := s.dueFiles(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{f.movieFile, f.ep1File, f.ep2File} {
		if !slices.Contains(due, id) {
			t.Fatalf("present file %d with a wanted subtitle is not due: %v", id, due)
		}
	}

	subPinExec(t, f.st, "UPDATE files SET state = 'gone' WHERE id = ?", f.ep1File)
	subPinExec(t, f.st, "UPDATE files SET slot_ids = '[]' WHERE id = ?", f.movieFile)
	due, err = s.dueFiles(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(due, f.ep1File) || slices.Contains(due, f.movieFile) {
		t.Fatalf("a gone file or a file with no slot is due: %v", due)
	}
	if !slices.Contains(due, f.ep2File) {
		t.Fatalf("the present file left is not due: %v", due)
	}

	subPinExec(t, f.st, "UPDATE files SET state = 'missing' WHERE id = ?", f.ep2File)
	if due, err = s.dueFiles(ctx, 50); err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("files not present are due: %v", due)
	}
	// Each of them is skipped by the search, which is why it must not be due.
	for _, id := range []int64{f.movieFile, f.ep1File, f.ep2File} {
		if _, err := s.load(ctx, id); err == nil {
			t.Fatalf("file %d loads for a search", id)
		}
	}

	// Back on disk, the File is due again.
	subPinExec(t, f.st, "UPDATE files SET state = 'present' WHERE id = ?", f.ep2File)
	if due, err = s.dueFiles(ctx, 50); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(due, f.ep2File) {
		t.Fatalf("a file back on disk is not due: %v", due)
	}
}
