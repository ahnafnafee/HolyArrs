package backups

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Began notes that this version now runs on the data: on the copies an update
// left, which version they came from, and in the settings, that an update
// backup is due. It is quick and comes before anything else changes the data,
// so a stop before those backups are made loses neither.
func (m *Manager) Began(ctx context.Context) error {
	last, err := m.setting(ctx, settingVersion)
	if err != nil {
		return err
	}
	es, _ := os.ReadDir(m.backupDir())
	for _, e := range es {
		if migrationCopyRx.MatchString(e.Name()) {
			if err := database.MarkUsed(filepath.Join(m.backupDir(), e.Name()), last, m.Version); err != nil {
				log.Printf("backup: %s could not be marked as used: %v", e.Name(), err)
			}
		}
	}
	if last == m.Version {
		return nil
	}
	return m.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := database.PutSetting(tx, "this_app", settingUpdateDue, last, domain.System, m.now()); err != nil {
			return err
		}
		return database.PutSetting(tx, "this_app", settingVersion, m.Version, domain.System, m.now())
	})
}

// Run is one turn of the backups loop: it finishes what an update left to do,
// then makes the scheduled backup when one is due.
func (m *Manager) Run(ctx context.Context) error {
	left := m.settle(ctx)
	err := m.Pass(ctx)
	if left == nil || ctx.Err() != nil {
		return err
	}
	log.Printf("backup: %v", left)
	m.mu.Lock()
	m.lastErr = left.Error()
	m.mu.Unlock()
	return left
}

// settle makes the backups an update left to do, once per start. The app
// already serves by then, as this takes many minutes on a large library. What
// fails is tried again next turn; AfterStart waits for the copies, as it drops
// older pre-update backups.
func (m *Manager) settle(ctx context.Context) error {
	if m.settled {
		return nil
	}
	if _, err := m.adopt(ctx); err != nil {
		return err
	}
	if err := m.AfterStart(ctx); err != nil {
		return err
	}
	m.settled = true
	return nil
}

// sizeOfAll is the size of the copies together: the least room their backup
// is sure to fit in.
func sizeOfAll(copies []rawCopy) (n int64) {
	for _, c := range copies {
		n += sizeOf(c.path)
	}
	return n
}
