package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestSpacePeakAndPriority(t *testing.T) {
	r := spaceRow{name: "archive", size: 79, protocol: "usenet"}
	left, out, copySize := r.amounts(160, 120, 0)
	disk := &volume{left: 210 - 5}
	if charge(r.name, map[*volume]int64{disk: left + out}, false) != nil || disk.left != 6 || copySize != 120 {
		t.Fatal(left, out, copySize, disk)
	}
	other := &volume{left: 100}
	hold := charge("next", map[*volume]int64{disk: 10, other: 15}, false)
	if hold == nil || hold.Short != 4 || hold.Behind != r.name || other.left != 100 {
		t.Fatal(hold)
	}
	if charge("other", map[*volume]int64{other: 10}, false) != nil {
		t.Fatal("unrelated drive blocked")
	}
	r.progress = 1
	if remaining, output, _ := r.amounts(160, 120, 40); remaining != 0 || output != 80 {
		t.Fatal(remaining, output)
	}
	rows := []spaceRow{{id: 1, position: 2}, {id: 2, position: 1}, {id: 3, finished: "2026-01-01", state: "finished"}, {id: 4, finished: "2026-01-02", state: "finished"}}
	slices.SortStableFunc(rows, beforeSpace)
	if rows[0].id != 4 || rows[2].id != 2 {
		t.Fatal(rows)
	}
}

func setSpace(t *testing.T, w *world, dir string, enabled bool) {
	t.Helper()
	b, _ := json.Marshal(SpaceSettings{Enabled: enabled, Percent: 160, Paths: map[int64]SpacePaths{1: {Download: dir}}})
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		return database.PutSetting(tx, "links", "unpack_space", string(b), domain.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSpaceHoldsLastGrabAndRetries(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "unpack_space")
	w, m := setup(t)
	ctx := context.Background()
	setSpace(t, w, "", true)
	run := grabRun(w, 5)
	if err := m.HandleGrab(ctx, run); err != nil {
		t.Fatal(err)
	}
	if run.Result()["space_wait"] == nil || w.countDownloads(t) != 0 || len(w.fake.added) != 0 || w.slot(t).State != "chosen" {
		t.Fatal(run.Result())
	}
	setSpace(t, w, t.TempDir(), true)
	if err := m.HandleGrab(ctx, grabRun(w, 5)); err != nil || w.countDownloads(t) != 1 {
		t.Fatal(err)
	}
	rows, err := spaceRows(ctx, w.s.Read())
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
}

func TestConcurrentSpaceReservations(t *testing.T) {
	w, m := setup(t)
	dir := t.TempDir()
	setSpace(t, w, dir, true)
	const free = 210 << 30
	m.diskSpace.free = func(string) (uint64, error) { return free, nil }
	type result struct {
		release func()
		wait    *spaceNotice
	}
	results := make(chan result, 2)
	for i := range 2 {
		go func() {
			release, wait := m.reserveSend(context.Background(), domain.Downloader{Protocol: "torrent", Meta: domain.Meta{ID: 1}}, domain.Release{Name: "test", Size: int64(free / 4 * 3)}, int64(i+1))
			results <- result{release, wait}
		}()
	}
	a, b := <-results, <-results
	if (a.wait == nil) == (b.wait == nil) {
		t.Fatal(a.wait, b.wait)
	}
	for _, r := range []result{a, b} {
		if r.release != nil {
			r.release()
		} else if r.wait.Short <= 0 {
			t.Fatal(r.wait)
		}
	}
}

func TestSpaceOnlyResumesOwnedPauses(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "unpack_space")
	w, m := setup(t)
	ctx := context.Background()
	w.exec(t, "UPDATE downloaders SET writable=1")
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.fake.set(hash, map[string]any{"name": "Movie", "category": "holyarrs", "state": "downloading", "progress": 0.2})
	setSpace(t, w, t.TempDir(), true)
	m.balanceSpace(ctx, map[int64]Job{id: {ID: hash, Size: 1 << 55, State: StateDownloading}})
	rows, err := spaceRows(ctx, w.s.Read())
	if err != nil || len(rows) != 1 || !rows[0].owned {
		t.Fatal(err, rows, m.spaceWaits(ctx))
	}
	w.fake.set(hash, map[string]any{"state": "pausedDL"})
	setSpace(t, w, "", false)
	restarted := &Manager{Store: w.s}
	restarted.balanceSpace(ctx, map[int64]Job{id: {ID: hash, State: StatePaused}})
	restarted.balanceSpace(ctx, map[int64]Job{id: {ID: hash, State: StatePaused}})
	w.fake.mu.Lock()
	defer w.fake.mu.Unlock()
	var starts int
	for _, s := range w.fake.steps {
		if s == "start "+hash {
			starts++
		}
	}
	if starts != 1 {
		t.Fatal(w.fake.steps)
	}
}

func TestSpaceManualPauseAndCancellation(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "unpack_space")
	w, m := setup(t)
	ctx := context.Background()
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.fake.set(hash, map[string]any{"name": "Movie", "category": "holyarrs", "state": "pausedDL", "progress": 0.2})
	w.exec(t, "UPDATE downloads SET state='paused' WHERE id=?", id)
	setSpace(t, w, t.TempDir(), true)
	w.mu.Lock()
	w.clock = w.clock.Add(48 * time.Hour)
	w.mu.Unlock()
	if _, err := m.SyncOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if d := w.download(t, id); d.State != "paused" || m.hasSpacePauses(ctx) {
		t.Fatal(d.State)
	}
	if err := m.markSpacePause(ctx, spaceRow{id: id, external: hash}, true); err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET state='failed' WHERE id=?", id)
	if m.hasSpacePauses(ctx) {
		t.Fatal("pause survived failure")
	}
}

func TestSpaceBudgetWhileUnpacking(t *testing.T) {
	w, m := setup(t)
	ctx := context.Background()
	dir := t.TempDir()
	const gb = 1 << 30
	m.diskSpace.free = func(string) (uint64, error) { return 131 * gb, nil }
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "where_files_go", "min_free_mb", "5120", domain.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE releases SET size=?,name='Show.rar' WHERE id=?", int64(79*gb), w.relID)
	w.exec(t, "UPDATE downloads SET state='downloading',progress=1 WHERE id=?", id)
	setSpace(t, w, dir, true)
	m.diskSpace.observed = map[int64]Job{id: {Detail: "Extracting"}}
	cfg, err := spaceSettings(ctx, w.s.Read())
	if err != nil {
		t.Fatal(err)
	}
	cfg.Percent = 152
	_, b, _ := m.budget(ctx, cfg)
	if b == nil || len(b.volumes) != 1 {
		t.Fatal(b)
	}
	disk := b.volumes[0]
	if disk.left < 5*gb || disk.left > 6*gb {
		t.Fatalf("left %d", disk.left)
	}
	if wait := charge("second", map[*volume]int64{disk: 10 * gb}, false); wait == nil || wait.Behind != "Show.rar" {
		t.Fatal(wait)
	}
}

func TestSpaceDisabledWithInvalidSettings(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "unpack_space")
	w, m := setup(t)
	ctx := context.Background()
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		return database.PutSetting(tx, "links", "unpack_space", `{"enabled":false,"paths":null}`, domain.System, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Grab(ctx, w.slotID, w.relID, domain.System); err != nil {
		t.Fatal(err)
	}
}
