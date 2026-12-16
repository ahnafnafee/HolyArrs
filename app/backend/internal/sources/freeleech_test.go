package sources

import (
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Source set to freeleech only refuses what the feed does not mark as free (#1289).
func TestFreeleechOnly(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`
	for _, f := range []string{`<torznab:attr name="downloadvolumefactor" value="0"/>`, `<torznab:attr name="tag" value="FreeLeech"/>`, `<torznab:attr name="downloadvolumefactor" value="0.5"/>`, `<torznab:attr name="downloadvolumefactor" value="1"/>`, `<torznab:attr name="tag" value="internal"/>`, ``} {
		feed += `<item><title>Dune.2021.1080p.WEB-DL.H264-GRP</title><link>http://x.test/a.torrent</link>` + f + `</item>`
	}
	items, err := parseItems([]byte(feed+`</channel></rss>`), "torrent")
	if err != nil || len(items) != 6 {
		t.Fatalf("items %d, %v", len(items), err)
	}
	for i, it := range items {
		free := i <= 1
		if it.Freeleech != free {
			t.Fatalf("item %d freeleech %v", i, it.Freeleech)
		}
		for _, only := range []bool{false, true} {
			rel := mediafiles.ReleaseFacts{Name: it.Title, Parse: releasename.Parse(it.Title, releasename.Hints{}), Protocol: "torrent", Freeleech: it.Freeleech}
			v := mediafiles.Judge(rel, mediafiles.SlotSet{FreeleechOnly: only, Out: true, Match: mediafiles.MatchRelease(rel.Parse, []mediafiles.TitleRef{{ID: 1, Name: "Dune", Year: 2021, Kind: "movie"}}), SlotIDs: []int64{1}}, mediafiles.PickRulesBody{})
			var got string
			for _, c := range v.Reasons {
				if c.Rule == "freeleech" {
					got = c.Effect
				}
			}
			want := ""
			if only {
				want = "fail"
				if free {
					want = "pass"
				}
			}
			if got != want {
				t.Fatalf("item %d only=%v: check %q, want %q", i, only, got, want)
			}
		}
	}
}

// Choose a release marks freeleech torrents whether or not the switch is on.
func TestReleaseViewCarriesFreeleech(t *testing.T) {
	if !releaseView(domain.Release{Name: "x", Parsed: map[string]any{freeleechKey: true}}).Freeleech {
		t.Fatal("a stored freeleech mark must reach the screen")
	}
	if releaseView(domain.Release{Name: "x", Parsed: map[string]any{}}).Freeleech {
		t.Fatal("no mark, no badge")
	}
}
