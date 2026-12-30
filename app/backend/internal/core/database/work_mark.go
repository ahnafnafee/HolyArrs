package database

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
)

// The work mark is a random number in each database file (SQLite's
// user_version, which nothing else uses). Every start writes a new one right
// before it may change files, and so does a command that changes the data. A
// copy that carries the same mark as the data lacks nothing.

// workMarkAt is where a database file's header holds it.
const workMarkAt = 60

// MarkHeader is how much of a database file MarkIn needs.
const MarkHeader = 100

// MarkWork gives both databases a new work mark.
func (s *Store) MarkWork(ctx context.Context) error {
	set := fmt.Sprintf("PRAGMA user_version = %d", 1+rand.Int32N(1<<31-1))
	write := func(tx *sql.Tx) error {
		_, err := tx.Exec(set)
		return err
	}
	return errors.Join(s.Write(ctx, write), s.WriteEvents(ctx, write))
}

// WorkMark is the mark of the database at path, 0 when no start left one.
func WorkMark(path string) (mark uint32, err error) {
	db, err := sql.Open("sqlite", FileURI(path)+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	err = db.QueryRow("PRAGMA user_version").Scan(&mark)
	return mark, err
}

// MarkIn is the mark in the first MarkHeader bytes of a finished copy, which
// has no WAL beside it.
func MarkIn(header []byte) uint32 {
	if len(header) < MarkHeader {
		return 0
	}
	return binary.BigEndian.Uint32(header[workMarkAt:])
}
