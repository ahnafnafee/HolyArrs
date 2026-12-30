package downloads

import (
	"context"
	"database/sql"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestRemoveStalledOffLeavesTheTorrent(t *testing.T) {
	for _, dead := range []bool{false, true} {
		w, m := setup(t)
		letChange(t, m)
		// No migration seeds this row; a save inserts it.
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'false', '', '{}', '', '{}')", SettingRemoveStalled)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		id := grabbed(t, w, m)
		d := w.download(t, id)
		if dead {
			m.failDead(context.Background(), w.downloader(t, d.DownloaderID), d, "stuck on metadata for 1 hour", m.settings(context.Background()))
		} else {
			w.clock = w.clock.Add(25 * time.Hour)
			_, _ = m.SyncOnce(context.Background())
		}
		if got := w.download(t, id); got.State != "failed" {
			t.Fatalf("dead %v: %s", dead, got.State)
		}
		if len(w.fake.deleted) != 0 {
			t.Fatalf("dead %v: removed %v", dead, w.fake.deleted)
		}
		if countEvents(t, w, "download_changed", id) != 1 {
			t.Fatalf("dead %v: no History note that it was left to seed", dead)
		}
	}
}

func TestKeepTagIsNeverFailedForStalling(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	w.fake.set(hash, map[string]any{"tags": "other, HolyArrs-Keep"})
	_, _ = m.SyncOnce(context.Background())
	w.clock = w.clock.Add(100 * time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if d := w.download(t, id); d.State != "stalled" || len(w.fake.deleted) != 0 {
		t.Fatalf("%s, removed %v", d.State, w.fake.deleted)
	}
}

// A tagged torrent never fails, so it must not count as a sign that the whole
// Downloader stopped: that would hold every other clock for good.
func TestKeptTorrentDoesNotHoldTheOthers(t *testing.T) {
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	list := []domain.Download{
		{ExternalID: "a", State: "stalled", Progress: 0.5, ProgressAt: &old},
		{ExternalID: "b", State: "stalled", Progress: 0.5, ProgressAt: &old},
	}
	have := map[string]Job{
		"a": {State: StateDownloading, Progress: 0.5, Tags: []string{KeepTag}},
		"b": {State: StateDownloading, Progress: 0.5},
	}
	if downloaderStuck(list, have, 6*time.Hour, time.Time{}, now) {
		t.Fatal("a kept torrent counted toward a stuck Downloader")
	}
}

// Seeding only means something for a torrent, so a stalled Usenet job is
// removed even with Remove stalled and dead torrents off.
func TestRemoveStalledOffStillRemovesAStalledUsenetJob(t *testing.T) {
	w, m := setup(t)
	letChange(t, m)
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'false', '', '{}', '', '{}')", SettingRemoveStalled)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	id := grabbed(t, w, m)
	if err := execSQL(w, "UPDATE downloaders SET protocol = 'usenet'"); err != nil {
		t.Fatal(err)
	}
	w.clock = w.clock.Add(25 * time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if got := w.download(t, id); got.State != "failed" {
		t.Fatalf("state %s, want failed", got.State)
	}
	if len(w.fake.deleted) == 0 {
		t.Fatal("the stalled Usenet job was left in the Downloader")
	}
	if countEvents(t, w, "download_changed", id) != 0 {
		t.Fatal("History says a Usenet job was left to seed")
	}
}
