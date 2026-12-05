package downloads

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

type addSpy struct {
	*seedEngine
	adds []AddRequest
}

func (s *addSpy) Add(_ context.Context, r AddRequest) (string, error) {
	s.adds = append(s.adds, r)
	return "", nil
}

// Transmission, Deluge, rTorrent and aria2 read a link HolyArrs could not
// read itself. A link HolyArrs refused because it leads to another local
// address than the Source's own is never handed on with local reach.
func TestTorrentSendKeepsTheSourcesOwnLocalHost(t *testing.T) {
	for _, adapter := range []string{"transmission", "deluge", "rtorrent", "aria2"} {
		t.Run(adapter, func(t *testing.T) {
			w, m := setup(t)
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("d4:infod4:name1:xee"))
			}))
			t.Cleanup(other.Close)
			for _, q := range []string{
				"UPDATE sources SET allow_local_network = 1, url = 'http://192.168.1.10:9696'",
				"UPDATE releases SET link_ref = '" + other.URL + "/x.torrent'",
				"UPDATE downloaders SET adapter = '" + adapter + "'",
			} {
				if err := execSQL(w, q); err != nil {
					t.Fatal(err)
				}
			}
			spy := &addSpy{seedEngine: &seedEngine{}}
			m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
			run := &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
			_ = m.HandleGrab(context.Background(), run)
			for _, r := range spy.adds {
				if r.AllowLocal && len(r.File) == 0 {
					t.Fatalf("the link to another local address went on with local reach: %+v", r.URL)
				}
			}
		})
	}
}

// A Source on this machine that may reach the local network still hands over
// a link on its own host and port: Transmission-style Downloaders get the file
// read here, and a qBittorrent on loopback gets the grab.
func TestLocalSourceOwnLinkStillSends(t *testing.T) {
	newOwn := func(t *testing.T, w *world) {
		own := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(grabPayload) }))
		t.Cleanup(own.Close)
		for _, q := range []string{
			"UPDATE sources SET allow_local_network = 1, url = '" + own.URL + "/api'",
			"UPDATE releases SET link_ref = '" + own.URL + "/x.torrent', info_hash = NULL",
		} {
			if err := execSQL(w, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, adapter := range []string{"transmission", "deluge", "rtorrent", "aria2"} {
		t.Run(adapter, func(t *testing.T) {
			w, m := setup(t)
			newOwn(t, w)
			if err := execSQL(w, "UPDATE downloaders SET adapter = '"+adapter+"'"); err != nil {
				t.Fatal(err)
			}
			spy := &addSpy{seedEngine: &seedEngine{}}
			m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
			run := &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
			_ = m.HandleGrab(context.Background(), run)
			if len(spy.adds) != 1 || string(spy.adds[0].File) != string(grabPayload) || !spy.adds[0].AllowLocal {
				t.Fatalf("the Source's own link was not sent with its file: %d adds", len(spy.adds))
			}
		})
	}
	t.Run("qbittorrent on loopback", func(t *testing.T) {
		w, m := setup(t)
		newOwn(t, w)
		if _, err := m.Grab(context.Background(), w.slotID, w.relID, domain.System); err != nil {
			t.Fatal(err)
		}
		if len(w.fake.added) != 1 {
			t.Fatalf("qBittorrent on loopback got %d adds", len(w.fake.added))
		}
	})
}

// qBittorrent and SABnzbd fetch a link themselves when the Source may reach the
// local network. A link on another local address is read here first instead,
// under the own-address rule, and so is refused; the Source's own link still
// goes through.
func TestLocalSourceLinkElsewhereIsReadHereFirst(t *testing.T) {
	for _, adapter := range []string{"qbittorrent", "sabnzbd"} {
		for _, own := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s own=%v", adapter, own), func(t *testing.T) {
				w, m := setup(t)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(grabPayload) }))
				t.Cleanup(srv.Close)
				srcURL := "http://192.168.1.10:9696"
				if own {
					srcURL = srv.URL
				}
				proto := map[string]string{"qbittorrent": "torrent", "sabnzbd": "usenet"}[adapter]
				for _, q := range []string{
					"UPDATE sources SET allow_local_network = 1, protocol = '" + proto + "', url = '" + srcURL + "'",
					"UPDATE releases SET protocol = '" + proto + "', info_hash = NULL, link_ref = '" + srv.URL + "/x'",
					"UPDATE downloaders SET adapter = '" + adapter + "', protocol = '" + proto + "'",
				} {
					if err := execSQL(w, q); err != nil {
						t.Fatal(err)
					}
				}
				spy := &addSpy{seedEngine: &seedEngine{}}
				m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
				run := &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
				_ = m.HandleGrab(context.Background(), run)
				if own && len(spy.adds) != 1 {
					t.Fatalf("the Source's own link was not sent: %d adds", len(spy.adds))
				}
				if !own && len(spy.adds) != 0 {
					t.Fatalf("a link on another local address went to %s: %+v", adapter, spy.adds[0].URL)
				}
			})
		}
	}
}

// A link off the Source's own address that could not be read here (a server
// error, a timeout) is not handed to the Downloader to read with local access.
func TestLocalSourceUnreadableLinkElsewhereIsNotHandedOn(t *testing.T) {
	w, m := setup(t)
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	t.Cleanup(broken.Close)
	fakeDNS(t, map[string]string{"pub.example": hostPort(t, broken)}, true)
	for _, q := range []string{
		"UPDATE sources SET allow_local_network = 1, url = 'http://192.168.1.10:9696'",
		"UPDATE releases SET link_ref = 'http://pub.example:" + portOf(t, broken) + "/x.torrent'",
		"UPDATE downloaders SET adapter = 'transmission'",
	} {
		if err := execSQL(w, q); err != nil {
			t.Fatal(err)
		}
	}
	spy := &addSpy{seedEngine: &seedEngine{}}
	m.Engine = func(domain.Downloader) (Engine, error) { return spy, nil }
	run := &jobs.Run{Job: domain.Job{Subject: &domain.Subject{Type: "slot", ID: w.slotID}, Params: map[string]any{"release_id": float64(w.relID)}, Attempt: 1, MaxAttempts: 5}}
	_ = m.HandleGrab(context.Background(), run)
	if len(spy.adds) != 0 {
		t.Fatalf("an unreadable link elsewhere was handed on: %+v", spy.adds[0].URL)
	}
}
