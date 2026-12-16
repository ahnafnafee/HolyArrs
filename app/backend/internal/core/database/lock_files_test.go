package database

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLockFilesCtxRespectsCancel(t *testing.T) {
	var s Store

	// Already cancelled context fails even when the lock is free.
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := s.LockFilesCtx(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled ctx: got %v, want context.Canceled", err)
	}

	// Waiting on a held lock returns when ctx expires.
	unlock := s.LockFiles()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.LockFilesCtx(ctx); !errors.Is(err, context.DeadlineExceeded) {
		unlock()
		t.Fatalf("held lock: got %v, want context.DeadlineExceeded", err)
	}
	unlock()

	// Once released, LockFilesCtx acquires and releases cleanly.
	unlock2, err := s.LockFilesCtx(context.Background())
	if err != nil {
		t.Fatalf("released lock: %v", err)
	}
	unlock2()
}
