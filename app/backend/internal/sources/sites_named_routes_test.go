package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// A named site from the add form to a grab, through the routes, the database
// and the vault: its key is never shown or stored in the clear, a new key
// works, and the link handed to the Downloader is the site's own.
func TestNamedSiteThroughTheRoutes(t *testing.T) {
	site := namedServer(t)
	for _, tc := range []struct{ uses, extra, link string }{
		{"torznab", "", "/get/1?k=go%2Bod"},
		{"newznab", "", "/get/1?k=go%2Bod"},
		{"unit3d", "", "/torrent/download/7.rsskey"},
		{"rss", `,"feed":"/feed.xml?cat=1&pass={key}"`, "/get/1?k=go%2Bod"},
	} {
		t.Run(tc.uses, func(t *testing.T) {
			s, err := database.Open(t.TempDir(), database.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			v, err := secrets.Open(context.Background(), s, make([]byte, secrets.KeySize))
			if err != nil {
				t.Fatal(err)
			}
			api := routesServer(t, s, v).URL + "/api/v1/sources"
			card := namedCard(t, tc.uses, tc.extra)
			restore := cards.UseForTest(map[string]*cards.Card{card.ID: card})
			defer restore()

			body := fmt.Sprintf(`{"name":"Mine","format":"site","site":%q,"url":%q,"allow_local_network":true`, card.ID, site.URL)
			if raw := string(do(t, "POST", api, body+"}", 400)); !strings.Contains(raw, "needs your key") {
				t.Fatalf("no key: %s", raw)
			}
			var x SourceView
			added := do(t, "POST", api, body+`,"api_key":"ba+od"}`, 201)
			if _ = json.Unmarshal(added, &x); x.NamedSite != card.ID || strings.Contains(string(added), "od\"") || strings.Contains(string(added), "%2Bod") {
				t.Fatalf("added %s", added)
			}
			one := fmt.Sprintf("%s/%d", api, x.ID)
			if raw := string(do(t, "POST", one+"/test", "", 200)); !strings.Contains(raw, "Key or password refused") {
				t.Fatalf("wrong key: %s", raw)
			}
			do(t, "PUT", one, `{"name":"Mine","api_key":"go+od"}`, 200)
			if raw := string(do(t, "POST", one+"/test", "", 200)); !strings.Contains(raw, `"ok":true`) {
				t.Fatalf("new key: %s", raw)
			}

			// The card goes; the saved Source searches, grabs and changes on.
			restore()
			var src domain.Source
			if err := database.Get(context.Background(), s.Read(), "sources", x.ID, &src); err != nil {
				t.Fatal(err)
			}
			if stored := fmt.Sprintf("%+v", src); strings.Contains(stored, "+od") || strings.Contains(stored, "%2Bod") {
				t.Fatalf("the key is stored in the clear: %s", stored)
			}
			cfg, err := ConfigFor(context.Background(), src, v)
			if err != nil {
				t.Fatal(err)
			}
			items, err := New(cfg).Feed(context.Background(), nil)
			if err != nil || len(items) != 1 {
				t.Fatalf("feed %+v %v", items, err)
			}
			kept := cleanLink(items[0].Link, secretValues(cfg))
			if strings.Contains(kept, "od") || strings.Contains(kept, "rsskey") {
				t.Fatalf("the Release keeps the key: %s", kept)
			}
			if link, err := grabWithSource(context.Background(), src, v, kept, strings.Contains(kept, hidden)); err != nil || link != site.URL+tc.link {
				t.Fatalf("grab %q %v", link, err)
			}
			want := 200
			if tc.uses == "rss" {
				// Without its card nothing says where the key goes in the address.
				want = 400
			}
			do(t, "PUT", one, `{"name":"Mine","api_key":"other"}`, want)
			if want == 400 {
				do(t, "PUT", one, fmt.Sprintf(`{"name":"Mine","url":"%s/feed.xml?cat=1&pass=go%%2Bod"}`, site.URL), 200)
				if raw := string(do(t, "POST", one+"/test", "", 200)); !strings.Contains(raw, `"ok":true`) {
					t.Fatalf("whole address: %s", raw)
				}
			}
		})
	}
}

// What a person turns off on a named site stays off.
func TestNamedSiteKeepsWhatIsTurnedOff(t *testing.T) {
	card := namedCard(t, "rss", `,"feed":"/feed.xml?pass={key}"`)
	defer cards.UseForTest(map[string]*cards.Card{card.ID: card})()
	in := Input{Name: "x", Format: "site", Site: card.ID, APIKey: "k", UseFor: &domain.SourceUse{}}
	var src domain.Source
	if _, _, err := fill(in, &src, true); err != nil || src.UseFor.Feed {
		t.Fatalf("%+v %v", src.UseFor, err)
	}
}

// The regular check for new Releases takes one from a named site, keeps its
// link without the key, and puts the key back for the Downloader.
func TestNamedSiteInTheFeedJob(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pass") != "go+od" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = fmt.Fprintf(w, `<rss><channel><item><title>%s</title><link>http://%s/get/1?k=go%%2Bod</link><size>4294967296</size><pubDate>%s</pubDate></item></channel></rss>`,
			web1080, r.Host, time.Now().Add(-time.Hour).Format(time.RFC1123Z))
	}))
	t.Cleanup(site.Close)
	f := seed(t, "")
	v, err := secrets.Open(context.Background(), f.s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	card := namedCard(t, "rss", `,"feed":"/feed.xml?cat=1&pass={key}"`)
	defer cards.UseForTest(map[string]*cards.Card{card.ID: card})()
	local, none := true, 0
	if _, err := Add(context.Background(), f.s, v, Input{Name: "Mine", Format: "site", Site: card.ID, URL: site.URL, APIKey: "go+od", AllowLocal: &local, MinSeeders: &none}, domain.System); err != nil {
		t.Fatal(err)
	}
	var got domain.Release
	sr := &Searcher{Store: f.s, Secrets: v, OnChosen: func(ctx context.Context, _, rel int64) {
		_ = database.Get(ctx, f.s.Read(), "releases", rel, &got)
	}}
	if j := runKind(t, f, sr, jobs.KindFeedCheck, nil, nil); j.State != "done" {
		t.Fatalf("feed job %s %v", j.State, j.Error)
	}
	if got.Name != web1080 || strings.Contains(got.LinkRef, "od") {
		t.Fatalf("chose %q with link %q", got.Name, got.LinkRef)
	}
	if link, err := GrabLink(context.Background(), f.s, v, got); err != nil || link != site.URL+"/get/1?k=go%2Bod" {
		t.Fatalf("grab %q %v", link, err)
	}
}
