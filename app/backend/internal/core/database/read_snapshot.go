package database

import (
	"context"
	"database/sql"
)

// Reader is the read surface shared by the main pool and a read transaction.
type Reader interface {
	Querier
	Lister
}

type readSnapshot struct {
	store *Store
	tx    *sql.Tx
}

type readSnapshotKey struct{}

// BeginRead returns a context whose Reader calls see one main database snapshot.
// Closing it releases the read connection. Writers can proceed in WAL mode.
func (s *Store) BeginRead(ctx context.Context) (context.Context, func(), error) {
	tx, err := s.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ctx, nil, err
	}
	return context.WithValue(ctx, readSnapshotKey{}, readSnapshot{s, tx}), func() { _ = tx.Rollback() }, nil
}

// Reader uses the calling operation's snapshot, or the regular read pool.
func (s *Store) Reader(ctx context.Context) Reader {
	if snap, ok := ctx.Value(readSnapshotKey{}).(readSnapshot); ok && snap.store == s {
		return snap.tx
	}
	return s.read
}

// PinRead fixes the snapshot of a BeginRead context now. SQLite takes it at
// the first read, not at BEGIN, so a revision checked afterwards matches it.
func (s *Store) PinRead(ctx context.Context) error {
	var n int
	return s.Reader(ctx).QueryRowContext(ctx, "SELECT 1 FROM sqlite_master LIMIT 1").Scan(&n)
}
