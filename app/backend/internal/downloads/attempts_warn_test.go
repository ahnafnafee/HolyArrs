package downloads

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// lostSend grabs a Release with a known info hash from a qBittorrent that drops
// the connection during the add and takes nothing.
func lostSend(t *testing.T) (w *world, m *Manager, adds *int) {
	t.Helper()
	fastQbitConfirm(t)
	w, m = setup(t)
	adds = new(int)
	s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/torrents/add" {
			*adds++
			c, _, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = c.Close()
			return
		}
		w.fake.ServeHTTP(rw, r)
	}))
	t.Cleanup(s.Close)
	w.exec(t, "UPDATE downloaders SET url = '"+s.URL+"'")
	if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); !errors.Is(err, ErrUncertain) {
		t.Fatalf("a dropped connection should leave the send unknown, got %v", err)
	}
	return w, m, adds
}

// A send qBittorrent never listed stays unknown: it keeps no history, so the
// torrent may have finished and been removed there. The look-up runs every
// minute, but the log says so once and then once a day.
func TestUnconfirmedSendIsNotLoggedEveryMinute(t *testing.T) {
	w, m, adds := lostSend(t)
	ctx := context.Background()
	logs := captureLog(t)
	w.advance(notArrivedGrace)
	warnings := func() int { return strings.Count(logs.String(), "could not confirm") }
	for range 60 {
		w.advance(time.Minute)
		m.settleAttempts(ctx)
	}
	if n := warnings(); n != 1 {
		t.Fatalf("%d warnings in an hour, want 1", n)
	}
	if !strings.Contains(logs.String(), errQbitNotListed.Error()) {
		t.Fatalf("the warning does not say why: %q", logs.String())
	}
	w.advance(24 * time.Hour)
	m.settleAttempts(ctx)
	m.settleAttempts(ctx)
	if n := warnings(); n != 2 {
		t.Fatalf("%d warnings after a day, want 2", n)
	}
	// Quiet is all that changes: the choice is kept and nothing is sent again.
	a, err := m.Attempts(ctx, 1)
	if err != nil || len(a) != 1 || a[0].State != "pending" || w.slot(t).State != mediafiles.SlotChosen || *adds != 1 {
		t.Fatalf("attempts %+v %v, slot %s, adds %d", a, err, w.slot(t).State, *adds)
	}
	// The torrent showing up late still becomes the Download.
	w.fake.set(hash, map[string]any{"name": "Dune", "category": "holyarrs", "state": "downloading"})
	m.settleAttempts(ctx)
	if got := w.slot(t); got.State != mediafiles.SlotDownloading || *adds != 1 {
		t.Fatalf("slot %s, adds %d", got.State, *adds)
	}
}

// Which look-ups count as the same warning: every way of not answering is one
// reason, a refused sign-in is another, each send has its own, and a long answer
// is cut.
func TestUnconfirmedSendReasons(t *testing.T) {
	_, m := setup(t)
	logs := captureLog(t)
	warn := func(attempt int64, err error) {
		m.warnUnconfirmed(attempt, "Dune", "Lab", errors.Join(ErrUncertain, err))
	}
	for _, tc := range []struct {
		name    string
		attempt int64
		err     error
		lines   int
	}{
		{"no answer", 1, &net.OpError{Op: "read", Err: errors.New("127.0.0.1:50001: connection reset")}, 1},
		{"no answer on another port", 1, &net.OpError{Op: "read", Err: errors.New("127.0.0.1:50002: connection reset")}, 1},
		{"a server error", 1, errDownloaderUnavailable, 1},
		{"a refused sign-in", 1, ErrQbitSignInNeeded, 2},
		{"the same again", 1, ErrQbitSignInNeeded, 2},
		{"another send", 2, ErrQbitSignInNeeded, 3},
		{"a long answer", 1, errors.New(strings.Repeat("x", 5000)), 4},
	} {
		warn(tc.attempt, tc.err)
		if n := strings.Count(logs.String(), "could not confirm"); n != tc.lines {
			t.Fatalf("%s: %d lines, want %d: %s", tc.name, n, tc.lines, logs.String())
		}
	}
	if n := strings.Count(logs.String(), "x"); n > 200 {
		t.Fatalf("a long answer was logged with %d characters", n)
	}
}

// Another reason is logged too; going back and forth between two known ones is
// not.
func TestUnconfirmedSendLogsANewReason(t *testing.T) {
	w, m, _ := lostSend(t)
	ctx := context.Background()
	logs := captureLog(t)
	w.advance(notArrivedGrace)
	for range 3 {
		w.advance(time.Minute)
		m.settleAttempts(ctx)
		w.fake.set(hash, map[string]any{"name": "Dune", "category": "other", "state": "downloading"})
		m.settleAttempts(ctx)
		w.fake.drop(hash)
	}
	if n := strings.Count(logs.String(), "could not confirm"); n != 2 {
		t.Fatalf("%d warnings for two reasons: %s", n, logs.String())
	}
}
