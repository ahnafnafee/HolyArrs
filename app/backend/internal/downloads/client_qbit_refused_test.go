package downloads

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// qBittorrent 5.x answers 409 where older ones answered "Fails.": both are a
// no about the torrent, so the Release is refused, unless the torrent is
// already there (a duplicate counts as a failure too).
func TestQbitAddRefusedTable(t *testing.T) {
	for _, c := range []struct {
		name        string
		fails, conf bool
		listed      string // category of a torrent already listed, "-" for none
		skip        bool
		wantID      bool
	}{
		{"old Fails., not listed", true, false, "-", false, false},
		{"409, not listed", false, true, "-", false, false},
		{"Fails., already listed in our category", true, false, "holyarrs", false, true},
		{"409, already listed in our category", false, true, "holyarrs", false, true},
		{"409, listed under another category", false, true, "other-app", false, false},
		{"409, listed but belongs to another download", false, true, "holyarrs", true, false},
		{"409, listed, no category of ours", false, true, "", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, u := startFake(t)
			f.addFails, f.addConflict = c.fails, c.conf
			if c.listed != "-" {
				f.set(hash, map[string]any{"name": "x", "category": c.listed, "state": "downloading"})
			}
			cat := "holyarrs"
			if c.listed == "" {
				cat = ""
			}
			r := AddRequest{URL: "http://fake-indexer/x.torrent", Category: cat, InfoHash: hash}
			if c.skip {
				r.Skip = map[string]bool{hash: true}
			}
			id, err := NewQbittorrent(u, nil).Add(context.Background(), r)
			if c.wantID {
				if err != nil || id != hash {
					t.Fatalf("want the listed torrent, got %q %v", id, err)
				}
				return
			}
			var rr releaseRefused
			if id != "" || !errors.As(err, &rr) {
				t.Fatalf("want a release refusal, got %q %v", id, err)
			}
		})
	}
}

// Another app answering 409 on the port is not qBittorrent's no.
func TestQbitAddConflictFromAnotherAppIsNotARefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/torrents/add" {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte("<html><title>Sonarr</title></html>"))
		}
	}))
	defer srv.Close()
	_, err := NewQbittorrent(srv.URL, nil).Add(context.Background(), AddRequest{URL: "http://fake-indexer/x.torrent", InfoHash: hash})
	var rr releaseRefused
	if err == nil || errors.As(err, &rr) {
		t.Fatalf("want a Downloader error, got %v", err)
	}
}

// A refusal without a hash (a link qBittorrent fetches itself) is still final.
func TestQbitAddRefusedWithoutHash(t *testing.T) {
	f, u := startFake(t)
	f.addConflict = true
	_, err := NewQbittorrent(u, nil).Add(context.Background(), AddRequest{URL: "http://fake-indexer/x.torrent"})
	var rr releaseRefused
	if !errors.As(err, &rr) {
		t.Fatalf("want a release refusal, got %v", err)
	}
}

// End to end on qBittorrent 5.x: the 409 turns the Release down at once and
// the Downloader is not put to rest.
func TestConflictSendTurnsTheReleaseDown(t *testing.T) {
	w, m := setup(t)
	w.fake.addConflict = true
	if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
		t.Fatalf("error %v, want the refusal handled", err)
	}
	if r := w.release(t); r.State != "turned_down" {
		t.Fatalf("release is %s, want turned_down", r.State)
	}
	if s := w.slot(t); s.State == "chosen" {
		t.Fatal("slot still chosen")
	}
	if d := w.downloader(t, 1); d.BackoffUntil != nil || d.State != "ok" || d.FailCount != 0 {
		t.Fatalf("downloader put to rest: %+v", d)
	}
}
