package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func rescanStore(t *testing.T) *database.Store {
	t.Helper()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "library_folders", &mediafiles.LibraryFolder{
			Label: "Movies", Kind: "movie", Path: t.TempDir(), Health: "ok",
		}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRescanAndAddVersionRespectContextWhileLockHeld(t *testing.T) {
	s := rescanStore(t)

	unlock := s.LockFiles()
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	svc := &Service{Store: s}
	if _, err := svc.Rescan(ctx, domain.System); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Rescan while lock held: got %v, want context.DeadlineExceeded", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel2()
	if _, err := AddVersion(ctx2, s, 1, VersionInput{Label: "4K"}, nil, time.Now(), domain.System); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("AddVersion while lock held: got %v, want context.DeadlineExceeded", err)
	}
}

// A folder removed or moved while an earlier folder was scanned must not be
// scanned from the list read at the start.
func TestRescanReadsEachFolderAgainUnderTheLock(t *testing.T) {
	s := rescanStore(t)
	unlock := s.LockFiles()
	type out struct {
		res RescanResult
		err error
	}
	done := make(chan out, 1)
	go func() {
		res, err := (&Service{Store: s}).Rescan(context.Background(), domain.System)
		done <- out{res, err}
	}()
	time.Sleep(200 * time.Millisecond)
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM library_folders")
		return err
	}); err != nil {
		unlock()
		t.Fatal(err)
	}
	unlock()
	got := <-done
	if got.err != nil || got.res.Folders != 0 || got.res.Unreachable != 0 {
		t.Fatalf("rescan of a removed folder: %+v %v", got.res, got.err)
	}
}

func TestRescanWaitsForAnAdoptInProgress(t *testing.T) {
	s := rescanStore(t)
	svc := &Service{Store: s}
	open, err := svc.lockAdopt(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := svc.Rescan(ctx, domain.System); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("rescan during an adopt: got %v", err)
	}
	// The waiting rescan holds no file lock, so imports go on.
	s.LockFiles()()
	if _, err := svc.adoptChoice(ctx, mediafiles.LibraryFolder{Kind: "movie"}, AdoptChoice{Folder: "x"}, domain.System); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second adopt: got %v", err)
	}
	open()
	if res, err := svc.Rescan(context.Background(), domain.System); err != nil || res.Folders != 1 {
		t.Fatalf("rescan after the adopt: %+v %v", res, err)
	}
}
