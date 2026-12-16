//go:build lab

package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// #1977 on the lab: an anime-group movie name with no year, from the
// reporter's report, goes from the app's own search to grabbed, finished in
// the lab qBittorrent and imported. Two other films' names listed next to it
// are refused.
//
//	HOLYARRS_LAB_SELF=<container> go test -tags lab -run TestLab1977 ./cmd/holyarrs/
func TestLab1977AnimeNameNoYear(t *testing.T) {
	const cat = "holyarrs-lab-1977"
	const want = "[Headset] PATLABOR EZY File 2 [BD 1080p HEVC Opus]"
	items := []labFeedItem{
		labOwnFile(t, cat, want, want+".mkv", 77),
		labOwnFile(t, cat, "[Headset] PATLABOR EZY File 3 [BD 1080p HEVC Opus]", "file3.mkv", 78),
		labOwnFile(t, cat, "[Grp] PATLABOR EZY File 2 [BD][1080p] [Returns]", "returns.mkv", 79),
	}
	src := labSameHostSource(t, items)
	x := newLabMovie(t, labMovieOpts{cat: cat, feed: src})
	if err := x.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name = 'Patlabor EZY File 2', sort_name = 'patlabor ezy file 2' WHERE id = ?", x.title)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	x.autoSearch(t)
	rels := x.releases(t)
	for _, it := range items[1:] {
		if r := rels[it.name]; r.Outcome == "chosen" || r.State == "chosen" {
			t.Fatalf("another film was chosen: %+v", r)
		}
	}
	f, row := x.untilPlaced(t)
	if got := x.labDownloads(); len(got) != 1 || got[want] != 1 {
		t.Fatalf("sent %v", got)
	}
	t.Logf("#1977: %q chosen (%s), imported as %s (%s, %s); File 3: %s %q; Returns: %s %q", want, rels[want].has("match.year_near"),
		f.RelativePath, f.PlacedBy, row.Phase, rels[items[1].name].Outcome, rels[items[1].name].has("match.none"),
		rels[items[2].name].Outcome, rels[items[2].name].has("match.needs_hand_pick"))
}

// labSameHostSource is a Torznab Source listing only items, with their
// torrents served from its own address, as a real Source has them.
func labSameHostSource(t *testing.T, items []labFeedItem) string {
	t.Helper()
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("http://%s:%d", os.Getenv("HOLYARRS_LAB_SELF"), l.Addr().(*net.TCPAddr).Port)
	torrents := map[string]string{}
	var list strings.Builder
	pub := time.Now().UTC().Format(time.RFC1123Z)
	for i, it := range items {
		path := fmt.Sprintf("/t%d.torrent", i)
		torrents[path] = it.link
		it.link = base + path
		list.WriteString(it.xml(pub))
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if up, ok := torrents[r.URL.Path]; ok {
			resp, err := http.Get(up)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = io.Copy(w, resp.Body)
			return
		}
		if r.URL.Query().Get("t") == "caps" {
			resp, err := http.Get("http://fake-indexer/api?t=caps")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			defer resp.Body.Close()
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.Copy(w, resp.Body)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><title>Lab 1977</title>%s</channel></rss>`, list.String())
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return base + "/api"
}
