package downloads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Source answer that is not an NZB is read once per grab, never again at once
// (#2312: five reads of the same file got an account warning). The first such
// answer only passes the Release over, as it may be a one-off limit page; a
// second one on a later grab turns the Release down so the next search moves
// on. A Newznab <error> is the Source's own and never turns the Release down.
func TestGrabReadsANonNZBAnswerOnce(t *testing.T) {
	for _, c := range []struct {
		name, body     string
		secondTurnDown bool
	}{
		{"page", `<html><body>Too many requests</body></html>`, true},
		{"text", "API limit reached", true},
		{"cut-off NZB", `<?xml version="1.0"?><nzb><file>`, true},
		{"damaged NZB", "\xef\xbb\xbf<nzb><file></nzb>", true},
		{"magnet-free empty root", `<?xml version="1.0"?><rss/>`, true},
		{"newznab error", `<?xml version="1.0"?><error code="429" description="Request limit reached"/>`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m, _ := journalWorld(t)
			f, base := startNZBGet(t)
			reads := 0
			s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				reads++
				_, _ = rw.Write([]byte(c.body))
			}))
			defer s.Close()
			w.exec(t, "UPDATE sources SET url = ?", s.URL)
			w.exec(t, "UPDATE releases SET link_ref = ?", s.URL+"/1.nzb")
			m.Engine = func(domain.Downloader) (Engine, error) { return NewNZBGet(base, f.user, f.pass, nil), nil }

			// First grab: one read, no retry, Release passed over, Slot wanted.
			if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
				t.Fatalf("first grab asks for a retry: %v", err)
			}
			state, _ := w.releaseState(t)
			if reads != 1 || f.adds != 0 || state != "passed_over" || w.slot(t).State != "wanted" {
				t.Fatalf("first: reads=%d adds=%d release=%s slot=%s", reads, f.adds, state, w.slot(t).State)
			}

			// A later search picks the same Release again.
			w.exec(t, "UPDATE releases SET state = 'chosen'")
			w.exec(t, "UPDATE slots SET state = 'chosen', chosen_release_id = ?", w.relID)
			if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
				t.Fatalf("second grab asks for a retry: %v", err)
			}
			state, _ = w.releaseState(t)
			want := "passed_over"
			if c.secondTurnDown {
				want = "turned_down"
			}
			if reads != 2 || state != want {
				t.Fatalf("second: reads=%d release=%s, want %s", reads, state, want)
			}
		})
	}
}

func TestOnlyNotNZB(t *testing.T) {
	page := fmt.Errorf("sending to A: %w", notAnNZB{msg: "page"})
	src := fmt.Errorf("sending to B: %w", notAnNZB{msg: "limit", source: true})
	down := fmt.Errorf("sending to C: %w", errDownloaderUnavailable)
	for _, c := range []struct {
		name   string
		err    error
		ok     bool
		source bool
	}{
		{"one", page, true, false},
		{"all", grabFailed{page, src}, true, false},
		{"first is the Source's", grabFailed{src, page}, true, true},
		{"the other did not answer", grabFailed{down, page}, true, false},
		{"the other refused it", grabFailed{page, fmt.Errorf("sending to D: %w", releaseRefused{"no"})}, false, false},
		{"none", grabFailed{}, false, false},
		{"other", errors.New("boom"), false, false},
	} {
		na, ok := onlyNotNZB(c.err)
		if ok != c.ok || ok && na.source != c.source {
			t.Errorf("%s: ok=%v source=%v", c.name, ok, na.source)
		}
	}
}

// The SABnzbd path reads a page once per grab too.
func TestGrabReadsANonNZBAnswerOnceForSABnzbd(t *testing.T) {
	srv, uploads, reads := uploadOnlySab(t, `<html>limit reached</html>`)
	w, m := setup(t)
	for _, q := range []string{
		"UPDATE downloaders SET adapter = 'sabnzbd', protocol = 'usenet', url = '" + srv.URL + "'",
		"UPDATE sources SET protocol = 'usenet', url = '" + srv.URL + "/api'",
		"UPDATE releases SET protocol = 'usenet', info_hash = NULL, link_ref = '" + srv.URL + "/nzb'",
	} {
		w.exec(t, q)
	}
	if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
		t.Fatalf("grab asks for a retry: %v", err)
	}
	state, _ := w.releaseState(t)
	if *reads != 1 || len(*uploads) != 0 || state != "passed_over" || w.slot(t).State != "wanted" {
		t.Fatalf("reads=%d uploads=%d release=%s slot=%s", *reads, len(*uploads), state, w.slot(t).State)
	}
}
