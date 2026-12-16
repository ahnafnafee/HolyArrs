package sources

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// One File row that cannot be read must not make every other episode look empty.
func TestLoadShowKeepsFilesBesideAnUnreadableOne(t *testing.T) {
	ctx := context.Background()
	f := seedShow(t, "http://example.invalid", nil)
	err := f.s.Write(ctx, func(tx *sql.Tx) error {
		for i, label := range []string{"S01E01", "S01E02"} {
			res, err := tx.Exec(`INSERT INTO files(created_at, created_by, updated_at, updated_by, version_id, relative_path, added_at, origin, placed_by)
				VALUES ('2026-01-01T00:00:00Z', '{"kind":"system"}', '2026-01-01T00:00:00Z', '{"kind":"system"}', ?, ?, '2026-01-01T00:00:00Z', 'imported', 'hardlink')`,
				f.verID, label+".mkv")
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			if _, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", id, f.slots[label]); err != nil {
				return err
			}
			if i == 1 {
				if _, err := tx.Exec("UPDATE files SET media_info = 'not json' WHERE id = ?", id); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var ti mediafiles.Title
	var ver mediafiles.Version
	if err := mediafiles.LoadTitle(ctx, f.s.Read(), f.titleID, &ti); err != nil {
		t.Fatal(err)
	}
	if err := mediafiles.LoadVersion(ctx, f.s.Read(), f.verID, &ver); err != nil {
		t.Fatal(err)
	}
	set, err := (&Searcher{Store: f.s}).loadShow(ctx, ti, ver)
	if err != nil {
		t.Fatal(err)
	}
	have := 0
	for _, e := range set.eps {
		if e.hasFile {
			have++
		}
	}
	if have != 1 {
		t.Fatalf("episodes with a file = %d, want 1", have)
	}
}
