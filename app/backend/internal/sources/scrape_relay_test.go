package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// noDirectScrape makes the direct UDP path fail the test if it is ever used.
func noDirectScrape(t *testing.T) {
	t.Helper()
	old := defaultScrape
	defaultScrape = func(context.Context, []string, []string) []map[string]ScrapeCounts {
		t.Error("the trackers were asked directly")
		return nil
	}
	t.Cleanup(func() { defaultScrape = old })
}

func relayServer(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	t.Setenv(scrapeRelayEnv, srv.URL)
}

func viaRelay(h string) []found {
	s := &Searcher{}
	all := []found{{item: Item{Title: "x", Protocol: "torrent", InfoHash: h, Seeders: ptr(203),
		Link: "magnet:?xt=urn:btih:" + h + "&tr=udp%3A%2F%2Ftracker.example.org%3A6969%2Fannounce"}}}
	s.realSeeders(context.Background(), all)
	return all
}

func TestRelay_AnswersBecomeRealSeedersAndBodyCarriesTrackersAndHashes(t *testing.T) {
	noDirectScrape(t)
	h := hashN(5)
	var got relayRequest
	var path, ctype string
	relayServer(t, func(w http.ResponseWriter, r *http.Request) {
		path, ctype = r.Method+" "+r.URL.Path, r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprintf(w, `{"answers":[{"tracker":"udp://a:1/announce","counts":{%q:{"seeders":9,"leechers":2,"completed":50}}},{"tracker":"udp://b:1/announce","counts":{%q:{"seeders":4,"leechers":0,"completed":1}}}]}`, h, h)
	})
	all := viaRelay(h)
	if *all[0].item.Seeders != 9 || all[0].item.ClaimedSeeders == nil || *all[0].item.ClaimedSeeders != 203 {
		t.Fatalf("item %+v", all[0].item)
	}
	if path != "POST /scrape" || ctype != "application/json" {
		t.Fatalf("request %s %s", path, ctype)
	}
	if len(got.Hashes) != 1 || got.Hashes[0] != h {
		t.Fatalf("hashes %v", got.Hashes)
	}
	want := map[string]bool{"udp://tracker.example.org:6969/announce": false, "udp://tracker.opentrackr.org:1337/announce": false}
	for _, tr := range got.Trackers {
		if _, ok := want[tr]; ok {
			want[tr] = true
		}
	}
	for tr, seen := range want {
		if !seen {
			t.Errorf("trackers %v lack %s", got.Trackers, tr)
		}
	}
}

func TestRelay_AnyFailureKeepsSiteNumberAndNeverGoesDirect(t *testing.T) {
	h := hashN(5)
	cases := map[string]http.HandlerFunc{
		"500":     func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"garbage": func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>nope") },
		"timeout": func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) },
	}
	for name, hnd := range cases {
		t.Run(name, func(t *testing.T) {
			noDirectScrape(t)
			relayServer(t, hnd)
			if name == "timeout" {
				old := relayClient.Timeout
				relayClient.Timeout = 50 * time.Millisecond
				t.Cleanup(func() { relayClient.Timeout = old })
			}
			all := viaRelay(h)
			if *all[0].item.Seeders != 203 || all[0].item.ClaimedSeeders != nil {
				t.Fatalf("changed: %+v", all[0].item)
			}
		})
	}
	t.Run("down", func(t *testing.T) {
		noDirectScrape(t)
		srv := httptest.NewServer(http.NotFoundHandler())
		t.Setenv(scrapeRelayEnv, srv.URL)
		srv.Close()
		all := viaRelay(h)
		if *all[0].item.Seeders != 203 {
			t.Fatalf("changed: %+v", all[0].item)
		}
	})
}

func TestRelay_UnsetUsesDirectScrape(t *testing.T) {
	t.Setenv(scrapeRelayEnv, "")
	var asked atomic.Int32
	old := defaultScrape
	defaultScrape = func(context.Context, []string, []string) []map[string]ScrapeCounts { asked.Add(1); return nil }
	t.Cleanup(func() { defaultScrape = old })
	viaRelay(hashN(5))
	if asked.Load() != 1 {
		t.Fatalf("direct scrape asked %d times", asked.Load())
	}
}
