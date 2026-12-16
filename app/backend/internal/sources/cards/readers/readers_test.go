package readers

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func spec(t *testing.T, s string) Spec {
	t.Helper()
	var x Spec
	if err := json.Unmarshal([]byte(s), &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func read(t *testing.T, s Spec, raw string) []Item {
	t.Helper()
	r, err := Compile(s, "https://example.org/base/")
	if err != nil {
		t.Fatal(err)
	}
	items, err := r.Read([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestJSONNestedWithParent(t *testing.T) {
	s := spec(t, `{"type":"json","items":"data.movies.*.torrents","fields":{
		"title":"{^title} ({^year}) {quality} {type|web=WEBRip,bluray=BluRay} -X",
		"hash":"hash","size":"size_bytes","seeders":"seeds","imdb":"^imdb_code"}}`)
	items := read(t, s, `{"data":{"movies":[{"title":"Heat","year":1995,"imdb_code":"tt0113277","torrents":[
		{"hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","quality":"1080p","type":"bluray","size_bytes":123,"seeds":7},
		{"hash":"BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB","quality":"720p","type":"other","size_bytes":5,"seeds":1}]}]}}`)
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	a := items[0]
	if a.Title != "Heat (1995) 1080p BluRay -X" || a.Size != 123 || *a.Seeders != 7 || a.IMDb != "113277" {
		t.Fatalf("%+v", a)
	}
	if items[1].Title != "Heat (1995) 720p -X" {
		t.Fatalf("unmapped value should drop: %q", items[1].Title)
	}
	if a.Link != "magnet:?xt=urn:btih:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&dn=Heat+%281995%29+1080p+BluRay+-X" {
		t.Fatalf("magnet %q", a.Link)
	}
}

func TestJSONObjectOfEntries(t *testing.T) {
	s := spec(t, `{"type":"json","items":"*.downloads","fields":{"title":"{^show} - {^episode} ({res}p)","link":"magnet"}}`)
	items := read(t, s, `{"b":{"show":"B","episode":"02","downloads":[{"res":"1080","magnet":"magnet:?xt=urn:btih:CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"}]},
		"a":{"show":"A","episode":"01","downloads":[{"res":"720","magnet":"magnet:?xt=urn:btih:DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"}]}}`)
	if len(items) != 2 || items[0].Title != "A - 01 (720p)" || items[0].InfoHash != "dddddddddddddddddddddddddddddddddddddddd" {
		t.Fatalf("%+v", items)
	}
	if got := read(t, s, `[]`); len(got) != 0 {
		t.Fatal("an empty list is no results, not an error")
	}
}

func TestJSONMissingListIsEmpty(t *testing.T) {
	s := spec(t, `{"type":"json","items":"data.movies","fields":{"title":"t","link":"l"}}`)
	if got := read(t, s, `{"data":{"movie_count":0}}`); len(got) != 0 {
		t.Fatal("no movies key means no results")
	}
}

func TestJSONNotList(t *testing.T) {
	r, _ := Compile(spec(t, `{"type":"json","items":"hits","fields":{"title":"title","link":"link"}}`), "https://example.org")
	for _, raw := range []string{`<html>hi</html>`, `{"error":"x"}`} {
		if _, err := r.Read([]byte(raw)); !errors.Is(err, ErrNotList) {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

func TestRSSWithTorznabAttrs(t *testing.T) {
	s := spec(t, `{"type":"rss","fields":{"title":"title","link":"enclosure@url","info":"comments","size":"size",
		"seeders":"attr:seeders","hash":"attr:infohash","date":"pubDate","category":"category"}}`)
	items := read(t, s, `<?xml version="1.0"?><rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
		<item><title>Show S01E01 1080p</title><comments>/details/1</comments><size>2048</size><category>5000</category>
		<pubDate>Mon, 02 Jan 2006 15:04:05 +0000</pubDate><enclosure url="https://example.org/dl/1.torrent" length="2048"/>
		<torznab:attr name="seeders" value="12"/><torznab:attr name="infohash" value="EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"/></item>
		</channel></rss>`)
	if len(items) != 1 {
		t.Fatalf("got %d", len(items))
	}
	a := items[0]
	if a.Link != "https://example.org/dl/1.torrent" || a.InfoURL != "https://example.org/details/1" || *a.Seeders != 12 ||
		a.Size != 2048 || a.Category != "5000" || !a.Published.Equal(time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC)) {
		t.Fatalf("%+v", a)
	}
}

func TestRSSNamespacedChildren(t *testing.T) {
	s := spec(t, `{"type":"rss","fields":{"title":"title","link":"link","seeders":"seeders","size":"size","hash":"infoHash"}}`)
	items := read(t, s, `<rss xmlns:nyaa="https://nyaa.si/xmlns/nyaa"><channel><item><title>X</title><link>https://example.org/1.torrent</link>
		<nyaa:seeders>5</nyaa:seeders><nyaa:size>1.5 GiB</nyaa:size><nyaa:infoHash>ffffffffffffffffffffffffffffffffffffffff</nyaa:infoHash></item></channel></rss>`)
	if len(items) != 1 || *items[0].Seeders != 5 || items[0].Size != 1610612736 || items[0].InfoHash == "" {
		t.Fatalf("%+v", items)
	}
}

func TestHTMLTable(t *testing.T) {
	s := spec(t, `{"type":"html","items":"table#res > tbody > tr:not-used","fields":{"title":"a"}}`)
	if _, err := Compile(s, "https://example.org"); err == nil {
		t.Fatal("unknown pseudo-class should be refused")
	}
	s = spec(t, `{"type":"html","items":"table#res tr.row","fields":{
		"title":"td.name a","info":{"from":"td.name a","attr":"href"},"link":{"from":"a[href^=magnet]","attr":"href"},
		"size":"td:nth-child(2)","seeders":"td:nth-child(3)","date":{"from":"td:last-child","re":"on (\\d{4}-\\d\\d-\\d\\d)"}},
		"signed_out_if":["Please log in"]}`)
	page := `<html><body><table id="res"><tbody>
		<tr><th>Name</th></tr>
		<tr class="row"><td class="name"><a href="/t/1">  The   Thing </a><a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111">m</a></td><td>1.2 GB</td><td>40</td><td>added on 2024-05-01</td></tr>
		<tr class="row other"><td class="name"><a href="/t/2">Other</a></td><td>3 MB</td><td>1</td><td>x</td></tr>
		</tbody></table></body></html>`
	items := read(t, s, page)
	if len(items) != 1 {
		t.Fatalf("a row with no link should be skipped, got %d", len(items))
	}
	a := items[0]
	if a.Title != "The Thing" || a.InfoURL != "https://example.org/t/1" || a.Size != 1288490188 || *a.Seeders != 40 ||
		a.InfoHash != "1111111111111111111111111111111111111111" || a.Published.Year() != 2024 {
		t.Fatalf("%+v", a)
	}
	r, _ := Compile(s, "https://example.org")
	if _, err := r.Read([]byte(`<p>Please log in</p>`)); !errors.Is(err, ErrSignedOut) {
		t.Fatal(err)
	}
}

func TestHTMLDeepPageIsQuick(t *testing.T) {
	s := spec(t, `{"type":"html","items":"div div div tr","fields":{"title":"a b c d","link":{"from":"a","attr":"href"}}}`)
	r, _ := Compile(s, "https://example.org")
	page := strings.Repeat("<div>", 250) + "<table><tr><td><a href=/x>t</a></td></tr></table>"
	start := time.Now()
	r.Read([]byte(page))
	if time.Since(start) > time.Second {
		t.Fatal("deep page too slow")
	}
	if _, err := r.Read([]byte(strings.Repeat("<div>", 300))); !errors.Is(err, ErrNotList) {
		t.Fatalf("too deep should be refused: %v", err)
	}
	start = time.Now()
	if _, err := r.Read([]byte(strings.Repeat("<b><i><div>", 200000))); !errors.Is(err, ErrNotList) || time.Since(start) > time.Second {
		t.Fatalf("hostile markup should be refused quickly: %v", err)
	}
	for _, bad := range []string{strings.Repeat("<div></span>", 2000), strings.Repeat("<div/>", 2000)} {
		if _, err := r.Read([]byte(bad)); !errors.Is(err, ErrNotList) {
			t.Fatalf("stray end tags and <div/> must not hide depth: %v", err)
		}
	}
}

func TestCompileRefusals(t *testing.T) {
	for _, c := range []string{
		`{"type":"json","items":"x","fields":{"link":"l"}}`,
		`{"type":"json","items":"x","fields":{"title":"t"}}`,
		`{"type":"json","items":"x","fields":{"title":"t","link":"l","colour":"c"}}`,
		`{"type":"csv","fields":{"title":"t","link":"l"}}`,
		`{"type":"json","items":"x","fields":{"title":{"from":"t","re":"no group"},"link":"l"}}`,
		`{"type":"json","items":"x","fields":{"title":"{open","link":"l"}}`,
	} {
		if _, err := Compile(spec(t, c), "https://example.org"); err == nil {
			t.Errorf("should refuse %s", c)
		}
	}
}

func TestValues(t *testing.T) {
	for in, want := range map[string]int64{"1024": 1024, "1 KiB": 1024, "1.5 GB": 1610612736, "1,5 GB": 1610612736, "1,234 MB": 1293942784, "": 0, "big": 0} {
		if got := Size(in); got != want {
			t.Errorf("Size(%q) = %d, want %d", in, got, want)
		}
	}
	if h := InfoHash("magnet:?xt=urn:btih:7NFUTGVJDI3NIJFBLOWDAA3RLMLWTGFE"); h != "fb4b499aa91a36d424a15bac3003715b176998a4" {
		t.Errorf("base32 magnet: %q", h)
	}
	if d := Date("1700000000", ""); d.Year() != 2023 {
		t.Errorf("unix date %v", d)
	}
	if n := Count("1,204"); n == nil || *n != 1204 {
		t.Error("count with comma")
	}
}

// TorrentDay writes an apostrophe as \' (PHP addslashes). The answer must
// still read, and every real escape must keep its meaning.
func TestJSONBackslashApostrophe(t *testing.T) {
	s := spec(t, `{"type":"json","items":"*","fields":{"title":"t","link":"u"}}`)
	raw := `[` +
		`{"t":"The Dog\'s Day","u":"/1"},` +
		`{"t":"Ends in \\","u":"/2"},` +
		`{"t":"C:\\'x'","u":"/3"},` +
		`{"t":"A\\\'B","u":"/4"},` +
		`{"t":"q \" t\tu \u00e9","u":"/5"}` +
		`]`
	want := []string{"The Dog's Day", `Ends in \`, `C:\'x'`, `A\'B`, "q \" t u é"}
	items := read(t, s, raw)
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d: %+v", len(items), len(want), items)
	}
	for i, w := range want {
		if items[i].Title != w {
			t.Errorf("item %d: title %q, want %q", i, items[i].Title, w)
		}
	}
}

// Broken answers without \' are still refused, and so is \' outside a string.
func TestJSONBackslashApostropheStillStrict(t *testing.T) {
	for _, raw := range []string{``, `[\'x\']`, `["a\'b\x"]`, `<html>it\'s</html>`} {
		if _, err := decodeJSON([]byte(raw)); err == nil {
			t.Errorf("%q: read, want refused", raw)
		}
	}
}
