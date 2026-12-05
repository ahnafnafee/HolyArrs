package downloads

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// noDeleteClient is a download client that cannot delete files, as slskd's
// plugin answers.
type noDeleteClient struct {
	pluginClient
	removes []bool
}

func (c *noDeleteClient) Remove(_ context.Context, _ string, deleteFiles bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removes = append(c.removes, deleteFiles)
	if deleteFiles {
		return errors.Join(errors.New("file deletion is not supported; remove with Keep files, then manage files in slskd"), ErrNotSupported)
	}
	return nil
}

func (c *noDeleteClient) calls() []bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]bool(nil), c.removes...)
}

// refusedRemoval removes a download with its files from a Downloader that
// refuses deleting files.
func refusedRemoval(t *testing.T) (*world, *Manager, int64, *noDeleteClient) {
	t.Helper()
	w, m := setup(t)
	letChange(t, m)
	id := grabbed(t, w, m)
	c := &noDeleteClient{}
	m.Engine = func(domain.Downloader) (Engine, error) { return c, nil }
	m.Forget(w.download(t, id).DownloaderID)
	note, err := m.RemoveSaid(context.Background(), id, RemoveChoice{DeleteFiles: true}, luis, "luis")
	if err != nil || !strings.Contains(note, "file deletion is not supported") {
		t.Fatalf("%q %v", note, err)
	}
	return w, m, id, c
}

// A refusal stops the timed tries, keeps the choice to delete the files, and
// says so in History once.
func TestRemovalRefusedStopsAsking(t *testing.T) {
	w, m, id, c := refusedRemoval(t)
	for range 3 {
		w.advance(2 * time.Hour)
		_, _ = m.SyncOnce(context.Background())
	}
	if got := c.calls(); len(got) != 1 {
		t.Fatalf("asked again after a refusal: %v", got)
	}
	if p := removalPending(t, w, id); !p.Valid || !p.Bool {
		t.Fatalf("delete files not kept: %+v", p)
	}
	if n := countEvents(t, w, "download_not_removed", id); n != 1 {
		t.Fatalf("%d refusal lines", n)
	}
	if s := lastSummary(t, w, "download_not_removed", id); !strings.Contains(s, "stops asking") {
		t.Fatalf("summary %q", s)
	}
}

// The person removes it again keeping its files, through the same remove.
func TestRefusedRemovalKeepingFiles(t *testing.T) {
	w, m, id, c := refusedRemoval(t)
	note, err := m.RemoveSaid(context.Background(), id, RemoveChoice{}, luis, "luis")
	if err != nil || note != "" {
		t.Fatalf("%q %v", note, err)
	}
	if got := c.calls(); len(got) != 2 || got[1] {
		t.Fatalf("calls %v", got)
	}
	if p := removalPending(t, w, id); p.Valid {
		t.Fatalf("still pending %+v", p)
	}
	if !strings.Contains(lastSummary(t, w, "download_removed", id), "on a later try") {
		t.Fatal("History does not say it was removed")
	}
	if _, err := m.RemoveSaid(context.Background(), id, RemoveChoice{}, luis, "luis"); !errors.Is(err, ErrNotActive) {
		t.Fatalf("removed twice: %v", err)
	}
}

// The person cancels it: nothing is asked of the Downloader any more.
func TestRefusedRemovalCancelled(t *testing.T) {
	w, m, id, c := refusedRemoval(t)
	if err := m.CancelRemoval(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if p := removalPending(t, w, id); p.Valid {
		t.Fatalf("still pending %+v", p)
	}
	if err := m.CancelRemoval(context.Background(), id); !errors.Is(err, ErrNoRemoval) {
		t.Fatalf("cancelled twice: %v", err)
	}
	w.advance(2 * time.Hour)
	_, _ = m.SyncOnce(context.Background())
	if got := c.calls(); len(got) != 1 {
		t.Fatalf("asked again after cancel: %v", got)
	}
}
