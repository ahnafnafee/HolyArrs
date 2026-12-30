package downloads

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The send record names its Release, and is still listed once that is gone.
func TestAttemptsNameTheirRelease(t *testing.T) {
	w, m, d := journalWorld(t)
	ctx := context.Background()
	e := &attemptEngine{add: func(AddRequest) (string, error) { return "", errors.Join(ErrUncertain, errors.New("timed out")) }}
	m.Engine = func(domain.Downloader) (Engine, error) { return e, nil }
	if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); !errors.Is(err, ErrUncertain) {
		t.Fatal(err)
	}
	var name string
	if err := m.Store.Read().QueryRowContext(ctx, "SELECT name FROM releases WHERE id = ?", w.relID).Scan(&name); err != nil {
		t.Fatal(err)
	}
	a, err := m.Attempts(ctx, d.ID)
	if err != nil || len(a) != 1 || name == "" || downloaderAttemptView(a[0]).ReleaseName != name {
		t.Fatal(a, err)
	}
	// A reused id must not lend its name to the old record.
	if err := m.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE releases SET created_at = '2020-01-01T00:00:00Z' WHERE id = ?", w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	a, err = m.Attempts(ctx, d.ID)
	if err != nil || len(a) != 1 || a[0].ReleaseName != "" {
		t.Fatal(a, err)
	}
}
