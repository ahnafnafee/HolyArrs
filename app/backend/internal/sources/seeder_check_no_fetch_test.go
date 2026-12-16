package sources

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A .torrent read counts against a private site's daily limit, so a search reads
// none, and only asks the trackers about hashes of Releases the Pick rules could take.
func TestSearch_SeederCheckFetchesNoTorrentFiles(t *testing.T) {
	var fetches atomic.Int32
	files := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { fetches.Add(1) }))
	t.Cleanup(files.Close)
	at := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC).Format(time.RFC1123Z)
	item := func(name, hash string) string {
		attr := ""
		if hash != "" {
			attr = fmt.Sprintf(`<torznab:attr name="infohash" value="%s"/>`, hash)
		}
		return fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate><enclosure url="%s/%s.torrent" length="8589934592" type="application/x-bittorrent"/><torznab:attr name="seeders" value="20"/>%s</item>`,
			name, at, files.URL, name, attr)
	}
	feed := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>` +
		item("Dune.Part.Two.2024.2160p.WEB.H265-BIG", hashN(1)) +
		item("Dune.Part.Two.2024.1080p.WEB.H264-HASHED", hashN(2)) +
		item("Dune.Part.Two.2024.1080p.WEB.H264-BARE", "") +
		item("Some.Other.Film.2024.1080p.WEB.H264-NOPE", hashN(3)) +
		`</channel></rss>`
	f := seed(t, feedServer(t, feed))
	var lg scrapeLog
	sr := &Searcher{Store: f.s, Scrape: lg.fn(nil)}
	if j := runSearch(t, f, sr); j.State != "done" {
		t.Fatalf("job %s: %+v", j.State, j.Error)
	}
	if n := fetches.Load(); n != 0 {
		t.Fatalf("the search read %d .torrent files", n)
	}
	var asked []string
	for _, c := range lg.calls {
		asked = append(asked, c...)
	}
	slices.Sort(asked)
	if got := strings.Join(slices.Compact(asked), " "); got != hashN(2) {
		t.Fatalf("asked about %s", got)
	}
}
