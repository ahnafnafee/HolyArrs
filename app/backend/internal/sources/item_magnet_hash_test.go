package sources

import "testing"

func TestParseItemsLearnsHashFromTorznabMagnetUrl(t *testing.T) {
	h := hashN(70)
	other := hashN(71)
	body := []byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>` +
		`<item><title>Knaben</title><enclosure url="http://prowlarr/2/download?x=1" length="5" type="application/x-bittorrent"/><torznab:attr name="seeders" value="4"/><torznab:attr name="magneturl" value="magnet:?xt=urn:btih:` + h + `&amp;dn=x"/></item>` +
		`<item><title>Both</title><enclosure url="http://prowlarr/2/download?x=2" length="5" type="application/x-bittorrent"/><torznab:attr name="infohash" value="` + other + `"/><torznab:attr name="magneturl" value="magnet:?xt=urn:btih:` + h + `"/></item>` +
		`<item><title>Junk</title><enclosure url="http://prowlarr/2/download?x=3" length="5" type="application/x-bittorrent"/><torznab:attr name="magneturl" value="magnet:?dn=nothing"/></item>` +
		`</channel></rss>`)
	items, err := parseItems(body, "torrent")
	if err != nil || len(items) != 3 {
		t.Fatalf("items %d, err %v", len(items), err)
	}
	if items[0].InfoHash != h || items[1].InfoHash != other || items[2].InfoHash != "" {
		t.Fatalf("hashes %q %q %q", items[0].InfoHash, items[1].InfoHash, items[2].InfoHash)
	}
	if items[0].Link != "http://prowlarr/2/download?x=1" {
		t.Fatalf("link changed: %s", items[0].Link)
	}
}
