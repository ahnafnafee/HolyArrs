package downloads

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// slowPlugin answers its list only so often, then times out.
type slowPlugin struct {
	*ownTypeSpy
	lists, failFrom int
}

func (s *slowPlugin) List(context.Context, string) ([]Job, error) {
	if s.lists++; s.failFrom > 0 && s.lists >= s.failFrom {
		return nil, errors.New("plugin timed out")
	}
	return s.jobs, nil
}

// realGuard puts the real guard around e, as a running HolyArrs does.
func realGuard(m *Manager, e Engine, name string) func(domain.Downloader) (Engine, error) {
	return func(d domain.Downloader) (Engine, error) {
		g := protectEngine(e, d, name).(*guardedEngine)
		g.keep = func(ctx context.Context, id string) string { return m.sharedKeep(ctx, g, d, []string{id})[id] }
		return g, nil
	}
}

// Whichever question to the plugin fails, the job is either removed with its
// files and History says so, or nothing is removed and it is asked again.
func TestClearPluginHistoryMatchesWhatWasRemoved(t *testing.T) {
	for failFrom := 0; failFrom <= 7; failFrom++ {
		t.Run(fmt.Sprintf("list %d fails", failFrom), func(t *testing.T) {
			w, m, id, spy := ownTypeDownload(t)
			slow := &slowPlugin{ownTypeSpy: spy, failFrom: failFrom}
			m.Engine = realGuard(m, slow, t.Name())
			m.Forget(w.download(t, id).DownloaderID)
			m.ClearFinished(context.Background(), id)
			at, _ := clearWait(t, w, id)
			if len(spy.removed) == 0 {
				if failFrom == 0 || !at.Valid || countEvents(t, w, "download_removed", id) != 0 {
					t.Fatalf("nothing removed, waiting %v, %d removals in History", at.Valid, countEvents(t, w, "download_removed", id))
				}
				return
			}
			if spy.removed[0] != "slsk-1|files" || at.Valid {
				t.Fatalf("removed %v, waiting %v", spy.removed, at.Valid)
			}
			if said := clearSummary(t, w, "download_removed", id); !strings.Contains(said, "and its files") {
				t.Fatalf("said %q", said)
			}
		})
	}
}

// Files another job uses stay, with the real guard too, and History says so.
func TestClearPluginGuardKeepsSharedFiles(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	spy.jobs = append(spy.jobs, Job{ID: "slsk-2", ContentPath: spy.jobs[0].ContentPath})
	m.Engine = realGuard(m, spy, t.Name())
	m.Forget(w.download(t, id).DownloaderID)
	m.ClearFinished(context.Background(), id)
	if len(spy.removed) != 1 || spy.removed[0] != "slsk-1|keep" {
		t.Fatalf("removed %v", spy.removed)
	}
	if said := clearSummary(t, w, "download_removed", id); !strings.Contains(said, "its files were kept: ") {
		t.Fatalf("said %q", said)
	}
}

// Library folders that cannot be read now are no reason to give up the files.
func TestClearPluginWaitsWhenLibraryFoldersCannotBeRead(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	if err := execSQL(w, `ALTER TABLE library_folders RENAME COLUMN stand_in TO stand_in_away`); err != nil {
		t.Fatal(err)
	}
	m.ClearFinished(context.Background(), id)
	if at, _ := clearWait(t, w, id); !at.Valid || len(spy.removed) != 0 {
		t.Fatalf("waiting %v, removed %v", at.Valid, spy.removed)
	}
}

// A track nobody has yet, and a music file the import could not tell the track
// of: the job may hold the only copy, so it stays, for Usenet and plugins.
func TestClearFinishedKeepsAnUnreadTrack(t *testing.T) {
	const unread = `[{"source_file":"/dl/Album/glss rvr.flac","target_slot_ids":[],"method":"skip","unread":true}]`
	const known = `[{"source_file":"/dl/Album/01 - Dawn.flac","target_slot_ids":[],"method":"skip"}]`
	for name, c := range map[string]struct {
		plan, slot, after string
		cleared           bool
	}{
		"track still wanted":             {plan: unread, slot: "wanted"},
		"another release is on hold":     {plan: unread, slot: "held"},
		"another release is coming":      {plan: unread, slot: "downloading"},
		"track is gone":                  {plan: unread, slot: "removed", cleared: true},
		"the person stopped looking":     {plan: unread, slot: "wanted", after: "UPDATE items SET keep_up_to_date = 0", cleared: true},
		"the file left is another track": {plan: known, slot: "wanted", cleared: true},
		"matched by hand since": {plan: unread, slot: "wanted", cleared: true, after: `INSERT INTO imports (state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
			VALUES ('done', '[]', '[{"source_file":"/dl/Album/glss rvr.flac","outcome":"placed"}]', '/dl', 'album', 'by_hand', '2026-01-03T00:00:00Z', '{}', '2026-01-03T00:00:00Z', '{}')`},
	} {
		for _, protocol := range []string{"soulseek", "usenet"} {
			t.Run(name+", "+protocol, func(t *testing.T) {
				w, m, id, spy := ownTypeDownload(t)
				if protocol == "usenet" {
					w.exec(t, "UPDATE downloaders SET adapter = 'sabnzbd', protocol = 'usenet'")
				}
				w.exec(t, "UPDATE items SET kind = 'track', keep_up_to_date = 1")
				w.exec(t, "UPDATE versions SET keep_up_to_date = 1")
				w.exec(t, "UPDATE slots SET state = ?", c.slot)
				w.exec(t, `INSERT INTO imports (download_id, state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
					VALUES (?, 'partly_done', ?, '[]', '/dl', 'album', 'auto', '2026-01-02T00:00:00Z', '{}', '2026-01-02T00:00:00Z', '{}')`, id, c.plan)
				if c.after != "" {
					w.exec(t, c.after)
				}
				m.ClearFinished(context.Background(), id)
				if got := len(spy.removed) == 1; got != c.cleared {
					t.Fatalf("cleared %v, want %v", got, c.cleared)
				}
				if c.cleared {
					return
				}
				if said := clearSummary(t, w, "download_not_removed", id); !strings.Contains(said, "Match it by hand") {
					t.Fatalf("said %q", said)
				}
			})
		}
	}
}

// A removal that ran out of time but did finish: History does not end on
// "Could not clear".
func TestClearPluginSaysTheJobIsGoneAfterASlowRemoval(t *testing.T) {
	w, m, id, spy := ownTypeDownload(t)
	now := time.Date(2026, 11, 11, 3, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return now }
	spy.err = errors.New("the plugin did not answer in time")
	m.ClearFinished(context.Background(), id)
	if countEvents(t, w, "download_not_removed", id) != 1 {
		t.Fatal("the slow removal is not in History")
	}
	spy.jobs = nil
	now = now.Add(time.Hour)
	m.retryClears(context.Background())
	if at, _ := clearWait(t, w, id); at.Valid {
		t.Fatal("still waiting")
	}
	// HolyArrs cannot tell who removed it, so it says only what is so.
	if said := clearSummary(t, w, "download_removed", id); !strings.Contains(said, "no longer in ") {
		t.Fatalf("said %q", said)
	}
}

// With the switch off nothing was going to be removed, so nothing is said.
func TestClearSaysNothingOfAnUnreadTrackWhenOff(t *testing.T) {
	w, m, id, _ := ownTypeDownload(t)
	w.exec(t, "UPDATE downloaders SET clear_finished = 0")
	w.exec(t, "UPDATE items SET kind = 'track', keep_up_to_date = 1")
	w.exec(t, "UPDATE slots SET state = 'wanted'")
	w.exec(t, `INSERT INTO imports (download_id, state, plan, result, from_path, kind, mode, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'partly_done', '[{"source_file":"/dl/a.flac","method":"skip","unread":true}]', '[]', '/dl', 'album', 'auto', '2026-01-02T00:00:00Z', '{}', '2026-01-02T00:00:00Z', '{}')`, id)
	m.ClearFinished(context.Background(), id)
	if n := countEvents(t, w, "download_not_removed", id); n != 0 {
		t.Fatalf("%d lines in History", n)
	}
}
