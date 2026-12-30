package metadata

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AnswerBytes is what the kept answers take in the copy of the main database
// at path, 0 when it has none or cannot be read.
func AnswerBytes(ctx context.Context, path string) int64 {
	db, err := sql.Open("sqlite", database.FileURI(path)+"?mode=ro")
	if err != nil {
		return 0
	}
	defer db.Close()
	var n int64
	_ = db.QueryRowContext(ctx, "SELECT coalesce(sum(length(body)+length(key)),0) FROM lookup_cache").Scan(&n)
	return n
}

// DropAnswers takes the kept answers out of the copy of the main database at
// path and gives their room back. HolyArrs fetches them again when it needs
// them. path is never the database in use. After an error it is still a sound
// copy, with or without the answers.
func DropAnswers(ctx context.Context, path string) error {
	small := path + ".small"
	defer os.Remove(small)
	if err := func() error {
		db, err := sql.Open("sqlite", database.FileURI(path)+"?_pragma=locking_mode(EXCLUSIVE)&_pragma=synchronous(OFF)")
		if err != nil {
			return err
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, "DELETE FROM lookup_cache"); err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, "VACUUM INTO ?", small)
		return err
	}(); err != nil {
		return fmt.Errorf("leaving the kept answers out: %w", err)
	}
	if err := os.Chmod(small, 0o600); err != nil {
		return err
	}
	return os.Rename(small, path)
}
