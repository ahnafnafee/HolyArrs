package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Stepped copy tuning: pages per step, the pause between steps that lets
// writes commit, and how many times the copy may start over (a write from
// another connection restarts it) before the last pass copies in one go.
var (
	stepPages     int32 = 256
	stepPause           = 20 * time.Millisecond
	stepRestarts        = 3
	stepBusyLimit       = time.Minute
	// betweenSteps runs after each step while no lock is held (tests).
	betweenSteps func()
)

// steppedCopy copies the database behind db into dst with SQLite's online
// backup API, a few pages at a time. With a rollback journal a reader blocks
// every commit, so a one-pass copy (VACUUM INTO) would hold all writes for as
// long as it runs; between steps the read lock is dropped and writes go on.
// Each write restarts the copy; after stepRestarts restarts the rest is
// copied in one pass, which holds writes like the old copy did. pages is how
// many go in one step, -1 for all of them.
func steppedCopy(db *sql.DB, dst string, pages int32) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		bc, ok := dc.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("driver has no backup API")
		}
		b, err := bc.NewBackup(fileURI(dst))
		if err != nil {
			return err
		}
		restarts, last := 0, -1
		busySince := time.Time{}
		for {
			n := pages
			if restarts >= stepRestarts {
				n = -1
			}
			more, err := b.Step(n)
			if err != nil {
				if isBusy(err) {
					if busySince.IsZero() {
						busySince = time.Now()
					} else if time.Since(busySince) > stepBusyLimit {
						_ = b.Finish()
						_ = os.Remove(dst)
						return fmt.Errorf("database stayed busy for %v: %w", stepBusyLimit, err)
					}
					time.Sleep(stepPause)
					continue
				}
				_ = b.Finish()
				_ = os.Remove(dst)
				return err
			}
			busySince = time.Time{}
			if !more {
				return b.Finish()
			}
			rem := b.Remaining()
			if last >= 0 && rem > last {
				restarts++
			}
			last = rem
			if betweenSteps != nil {
				betweenSteps()
			}
			time.Sleep(stepPause)
		}
	})
}

func isBusy(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	c := se.Code() & 0xff
	return c == sqlite3.SQLITE_BUSY || c == sqlite3.SQLITE_LOCKED
}
