package metadata

import (
	"testing"
	"time"
)

// A connection left quiet for long can be dead without either end knowing, so
// the pool to outside sources must let go of it well before a minute.
func TestSourceConnectionsAreNotKeptIdle(t *testing.T) {
	for _, standIn := range []bool{false, true} {
		if got := publicTransport(standIn).IdleConnTimeout; got <= 0 || got > 15*time.Second {
			t.Errorf("standIn %v: idle connections are kept for %v, want at most 15s", standIn, got)
		}
	}
}

// TMDB reads through an outside-source client give up on a quiet kept
// connection well before the client's own limit.
func TestSourceClientsAskTMDBAgain(t *testing.T) {
	c := NewModes(func(string) string { return "" }).Client(true, nil)
	f, ok := c.Transport.(modeGuard).next.(*freshRetry)
	if !ok {
		t.Fatalf("the client's transport is %T, want a freshRetry", c.Transport.(modeGuard).next)
	}
	if f.host != tmdbHost || f.wait <= 0 || f.wait > 2*time.Second {
		t.Errorf("asks %q again after %v, want %q within 2s", f.host, f.wait, tmdbHost)
	}
}
