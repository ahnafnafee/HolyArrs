package downloads

import (
	"context"
	"database/sql"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The storage groups read what downloads not imported yet bring, finished
// ones too, where they are saved as HolyArrs sees them, and nothing of
// downloads that failed.
func TestPendingDownloadsForStorageGroups(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	d, err := Add(ctx, s, v, Input{Name: "n", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var running, failed, seeding int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE downloaders SET path_map = ? WHERE id = ?", `[{"theirs": "/data", "ours": "/mnt/data"}]`, d.ID); err != nil {
			return err
		}
		files := []domain.SeenFile{{Name: "a.mkv", Size: 1000, Progress: 0.25}, {Name: "b.nfo", Size: 200, Progress: 1}}
		r := &domain.Download{DownloaderID: d.ID, SlotIDs: []int64{}, ExternalID: "r", State: "downloading", FilesSeen: files, SavePath: "/data/movies", StartedBy: domain.System}
		var err error
		if running, err = database.Insert(tx, "downloads", r, domain.System); err != nil {
			return err
		}
		f := &domain.Download{DownloaderID: d.ID, SlotIDs: []int64{}, ExternalID: "f", State: "failed", FilesSeen: files, StartedBy: domain.System}
		if failed, err = database.Insert(tx, "downloads", f, domain.System); err != nil {
			return err
		}
		done := []domain.SeenFile{{Name: "c.mkv", Size: 500, Progress: 1}}
		sd := &domain.Download{DownloaderID: d.ID, SlotIDs: []int64{}, ExternalID: "s", State: "seeding", FilesSeen: done, SavePath: "/other", StartedBy: domain.System}
		seeding, err = database.Insert(tx, "downloads", sd, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got := PendingDownloads(s.Read())(ctx, []int64{running, failed, seeding, 9999})
	p, ok := got[running]
	sp := got[seeding]
	if len(got) != 2 || !ok || p.Size != 1200 || p.Left != 750 || p.SavePath != "/mnt/data/movies" || sp.Size != 500 || sp.Left != 0 || sp.SavePath != "/other" {
		t.Fatalf("got %+v", got)
	}
}

// A download with no file list yet (SABnzbd sends none) counts its release's
// size, less what it has fetched.
func TestPendingDownloadsFallBackToReleaseSize(t *testing.T) {
	ctx := context.Background()
	s, v := openSettingsWorld(t)
	d, err := Add(ctx, s, v, Input{Name: "n", Adapter: "nzbget", URL: "http://10.0.0.5:6789"}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var dl int64
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO sources (id, created_at, created_by, updated_at, updated_by, name, protocol, format, url) VALUES (77, '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'src', 'usenet', 'newznab', 'http://x')`); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO releases (created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, size, found_by) VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 77, 'x', 'l', 'usenet', 4000, 'feed')`)
		if err != nil {
			return err
		}
		rid, _ := res.LastInsertId()
		r := &domain.Download{DownloaderID: d.ID, ReleaseID: &rid, SlotIDs: []int64{}, ExternalID: "q", State: "downloading", Progress: 0.25, StartedBy: domain.System}
		dl, err = database.Insert(tx, "downloads", r, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	p := PendingDownloads(s.Read())(ctx, []int64{dl})[dl]
	if p.Size != 4000 || p.Left != 3000 {
		t.Fatalf("got %+v, want the release size 4000 with 3000 left", p)
	}
}
