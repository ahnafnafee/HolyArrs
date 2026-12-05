package downloads

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// addImport records an import of the download in the given state, newer than
// any before it.
func addImport(t *testing.T, w *world, id int64, state, result string) {
	t.Helper()
	w.exec(t, `INSERT INTO imports (download_id, state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, '[]', ?, '/data/downloads/complete/x', 'movie', 'auto', '2026-01-02T00:00:00Z', '{}', '2026-01-02T00:00:00Z', '{}')`, id, state, result)
}

// refusedSeeding is a finished torrent whose movie import was refused, as the
// importer leaves it, on a Downloader set to remove after seeding at a ratio
// of 2.
func refusedSeeding(t *testing.T, j Job) (*world, *Manager, int64, *seedEngine) {
	t.Helper()
	w, m, id, eng := seededDownload(t, "qbittorrent", `{"ratio":2}`, j)
	w.exec(t, "DELETE FROM imports")
	addImport(t, w, id, "rejected", "[]")
	w.exec(t, "UPDATE slots SET state = 'rejected', active_download_id = NULL")
	return w, m, id, eng
}

// removalPending is the download's removal_pending, or -1 for none.
func (w *world) removalPending(t *testing.T, id int64) int64 {
	t.Helper()
	var p sql.NullInt64
	if err := w.s.Read().QueryRow("SELECT removal_pending FROM downloads WHERE id = ?", id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	if !p.Valid {
		return -1
	}
	return p.Int64
}

// A refused torrent is not removed at once: it seeds until its goal is met and
// Remove after seeding then takes it with its files.
func TestRefusedTorrentSeedsBeforeRemoval(t *testing.T) {
	w, m, id, eng := refusedSeeding(t, Job{Detail: "uploading", Ratio: 0.5})
	ctx := context.Background()
	if err := m.Discard(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 0 || w.removalPending(t, id) != removalAfterSeeding {
		t.Fatalf("removed %v at once, removal_pending %d", eng.removed, w.removalPending(t, id))
	}
	if countEvents(t, w, "download_changed", id) != 1 {
		t.Fatal("History does not say the torrent stays to seed")
	}
	m.retryRemovals(ctx)
	m.cleanSeeded(ctx)
	if len(eng.removed) != 0 || w.download(t, id).State != "finished" {
		t.Fatalf("removed before its seeding goal: %v", eng.removed)
	}
	eng.jobs[0].Ratio = 2
	m.cleanSeeded(ctx)
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|files" {
		t.Fatalf("removed %v once seeded", eng.removed)
	}
	d := w.download(t, id)
	if d.State != "cleaned" || d.StateReason == nil || !strings.Contains(*d.StateReason, "refused") || w.removalPending(t, id) != -1 {
		t.Fatalf("download %s %v, removal_pending %d", d.State, d.StateReason, w.removalPending(t, id))
	}
}

// A refused torrent imported by hand since goes as any imported torrent, its
// files kept unless the Downloader says to delete them.
func TestRefusedTorrentImportedByHandSince(t *testing.T) {
	w, m, id, eng := refusedSeeding(t, Job{Detail: "uploading", Ratio: 2})
	if err := m.Discard(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	addImport(t, w, id, "done", `[{"source_file":"x.mkv","outcome":"placed"}]`)
	m.cleanSeeded(context.Background())
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|keep" {
		t.Fatalf("removed %v", eng.removed)
	}
}

// A refused Usenet job has no seeding to finish, so it goes at once.
func TestRefusedUsenetGoesAtOnce(t *testing.T) {
	w, m, id, eng := refusedSeeding(t, Job{Detail: "uploading"})
	w.exec(t, "UPDATE downloaders SET protocol = 'usenet', after_import = 'leave'")
	if err := m.Discard(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(eng.removed) != 1 || eng.removed[0] != hash+"|files" || w.removalPending(t, id) != -1 {
		t.Fatalf("removed %v, removal_pending %d", eng.removed, w.removalPending(t, id))
	}
}

// A refused torrent left to seed is not in use: sent again, its row starts
// afresh and is no longer removed after seeding.
func TestResendTakesOverARefusedTorrentLeftToSeed(t *testing.T) {
	w, m := setup(t)
	old := w.oldRow(t, 1, hash, "finished")
	w.exec(t, "UPDATE downloads SET removal_pending = ? WHERE id = ?", removalAfterSeeding, old)
	id, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatalf("the same torrent was not sent again: %v", err)
	}
	w.wantResent(t, id, old)
	if p := w.removalPending(t, id); p != -1 {
		t.Fatalf("removal_pending %d carried over", p)
	}
}

// A download an import placed files from, or was cut short placing them,
// backs the Library: a later refusal never removes it, at once or after
// seeding.
func TestRefusedAfterPartialImportIsKept(t *testing.T) {
	for _, earlier := range []struct{ state, result string }{
		{"partly_done", `[{"source_file":"a.mkv","outcome":"placed"}]`},
		{"done", "[]"},
		{"placing", "[]"},
		{"failed", `[{"source_file":"a.mkv","outcome":"placing"}]`},
	} {
		for _, protocol := range []string{"torrent", "usenet"} {
			w, m, id, eng := refusedSeeding(t, Job{Detail: "uploading", Ratio: 2})
			w.exec(t, "DELETE FROM imports")
			addImport(t, w, id, earlier.state, earlier.result)
			addImport(t, w, id, "rejected", "[]")
			w.exec(t, "UPDATE downloaders SET protocol = ?", protocol)
			if err := m.Discard(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			if protocol == "torrent" {
				m.cleanSeeded(context.Background())
			}
			if len(eng.removed) != 0 || w.removalPending(t, id) != -1 {
				t.Fatalf("%s then rejected, %s: removed %v, removal_pending %d", earlier.state, protocol, eng.removed, w.removalPending(t, id))
			}
		}
	}
}
