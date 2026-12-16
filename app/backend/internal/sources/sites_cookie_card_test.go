package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// tdAnswer is a TorrentDay-style list: one title written with \' and one
// release named "Login", which must not read as a sign-in page.
const tdAnswer = `[{"t":101,"c":7,"size":1000,"seeders":3,"leechers":1,"completed":9,"ctime":1777340600,"category":"TV/x264","name":"Ocean\'s Eleven 2001 1080p","imdb-id":"tt0240772"},` +
	`{"t":102,"c":48,"size":2000,"seeders":5,"leechers":0,"completed":4,"ctime":1777340500,"category":"Movies/x265","name":"Login 2019 1080p","imdb-id":"tt0000001"}]`

// cookieCard is a site card that signs in with the browser cookie, shaped
// like the TorrentDay card. It is not in the built-in list, so the tests use
// it directly.
const cookieCardJSON = `{"format":1,"id":"cookiesite","name":"CookieSite","about":"Test site that signs in by cookie.","languages":["en"],"kinds":["movie","tv","music"],"private":true,
"addresses":["https://cookiesite.test"],"sign_in":{"type":"cookie"},"pacing":{"gap_ms":3000,"per_hour":60,"timeout_ms":30000},
"search":{"path":"/t.json?25;96;q={text}","headers":{"Cookie":"{cookie}","Accept":"application/json"}},
"latest":{"path":"/t.json?25;96;","headers":{"Cookie":"{cookie}","Accept":"application/json"}},
"reader":{"type":"json","items":"*","fields":{"title":"name","link":"/download.php/{t}/{t}.torrent","info":"/details.php?id={t}","size":"size","seeders":"seeders","leechers":"leechers","grabs":"completed","date":"ctime","category":"category","imdb":"imdb-id","id":"t"},
"signed_out_if":["<!doctype html","<html"],"blocked_if":["Just a moment"]},"maintainers":["test"]}`

func cookieCard(t *testing.T) *cards.Card {
	t.Helper()
	c, err := cards.Parse([]byte(cookieCardJSON))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const tdCookie = "uid=1; pass=secretpass"

// tdServer answers the list only to the right cookie; an old cookie is sent
// to the sign-in page, as the site does.
func tdServer(t *testing.T, hits *atomic.Int32, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch {
		case status != 0:
			w.WriteHeader(status)
		case r.URL.Path == "/login.php":
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body><form action=\"/login.php\">Sign in</form></body></html>"))
		case r.URL.Path != "/t.json" || !strings.HasPrefix(r.URL.RawQuery, "25;96;"):
			t.Errorf("request %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		case r.Header.Get("Cookie") != tdCookie:
			http.Redirect(w, r, "/login.php", http.StatusFound)
		default:
			if r.Header.Get("User-Agent") != "Mozilla/5.0 Test" {
				t.Errorf("agent %q", r.Header.Get("User-Agent"))
			}
			_, _ = w.Write([]byte(tdAnswer))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// tdSearch searches the cookie card on srv as a Source with this cookie.
func tdSearch(t *testing.T, url, cookie string, q Query) ([]Item, error) {
	c := New(Config{URL: url, Format: "site", Site: "cookiesite", Protocol: "torrent", AllowLocal: true, APIKey: cookie, SiteAgent: " Mozilla/5.0 Test "})
	return c.cardSearch(context.Background(), cookieCard(t), url, q)
}

// The pasted cookie goes in the header, never in a link; \' titles read and
// a release named "Login" is a result, not a sign-out.
func TestCookieCardSearch(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := tdServer(t, &hits, 0)
	for _, q := range []Query{{Title: "Ocean's Eleven", Year: 2001}, {feed: true}, {TV: true, Title: "Show", Season: 1, Episode: "1"}, {Music: true, Artist: "A", Album: "B"}} {
		items, err := tdSearch(t, srv.URL, "Cookie: "+tdCookie+";\n", q)
		if err != nil || len(items) != 2 {
			t.Fatalf("%+v: items %v err %v", q, items, err)
		}
		if items[0].Title != "Ocean's Eleven 2001 1080p" || items[1].Title != "Login 2019 1080p" {
			t.Fatalf("titles %q %q", items[0].Title, items[1].Title)
		}
		for _, it := range items {
			if strings.Contains(it.Link+it.InfoURL+it.GUID, "secretpass") || !strings.HasSuffix(it.Link, ".torrent") || !strings.Contains(it.InfoURL, "/details.php?id=") {
				t.Fatalf("item %+v", it)
			}
		}
	}
}

func TestCookieCardWithoutCookieAsksForIt(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := tdServer(t, &hits, 0)
	var se *Error
	_, err := tdSearch(t, srv.URL, "  ", Query{Title: "x"})
	if !errors.As(err, &se) || se.Kind != KindLoginRefused || se.Msg != "CookieSite needs your browser cookie" || hits.Load() != 0 {
		t.Fatalf("err %v hits %d", err, hits.Load())
	}
}

// An old cookie lands on the sign-in page; a refused one gets 401/403. Both
// say what to do, and neither message carries the cookie.
func TestCookieCardOldCookie(t *testing.T) {
	t.Parallel()
	for _, status := range []int{0, http.StatusForbidden, http.StatusUnauthorized} {
		var hits atomic.Int32
		srv := tdServer(t, &hits, status)
		var se *Error
		_, err := tdSearch(t, srv.URL, "uid=1; pass=oldpass", Query{Title: "x"})
		if !errors.As(err, &se) || se.Kind != KindLoginRefused || se.Msg != "CookieSite no longer takes the cookie; copy a fresh one" || strings.Contains(err.Error(), "oldpass") {
			t.Fatalf("status %d: err %v", status, err)
		}
	}
}

type tdSecrets map[int64]string

func (s tdSecrets) Get(_ context.Context, id int64) (string, error) { return s[id], nil }

// The .torrent is fetched with the cookie for a cookie card only.
func TestCookieCardFileHeader(t *testing.T) {
	ref := int64(7)
	sec := tdSecrets{7: "Cookie: " + tdCookie}
	td := domain.Source{URL: "https://cookiesite.test", SecretRef: &ref, Extra: map[string]string{extraSiteKind: "cookiesite", extraSiteAgent: "UA"}}
	h, err := cookieFileHeader(context.Background(), td, sec)
	if err != nil || h.Get("Cookie") != tdCookie || h.Get("User-Agent") != "UA" {
		t.Fatalf("header %v err %v", h, err)
	}
	if h, err := cookieFileHeader(context.Background(), td, tdSecrets{}); h != nil || err != nil {
		t.Fatalf("no cookie: %v %v", h, err)
	}
	pub := domain.Source{URL: "https://api.knaben.org", SecretRef: &ref, Extra: map[string]string{extraSiteKind: "knaben"}}
	if h, err := FileHeader(context.Background(), pub, sec); h != nil || err != nil {
		t.Fatalf("public site got %v %v", h, err)
	}
}

// TorrentDay is in the add list with its card's address and pacing.
func TestTorrentDayIsAddable(t *testing.T) {
	s, ok := SiteByID("torrentday")
	if !ok || !s.Private || s.URL != "https://www.torrentday.com" || s.GapMS != 3000 || s.PerHour != 60 {
		t.Fatalf("site %+v ok %v", s, ok)
	}
}

// A TorrentDay Source searches through the shipped card on a stand-in
// server: the cookie goes in the header and the .torrent is fetched with it.
func TestTorrentDaySearchesWithShippedCard(t *testing.T) {
	var hits atomic.Int32
	srv := tdServer(t, &hits, 0)
	c := New(Config{URL: srv.URL, Format: "site", Site: "torrentday", Protocol: "torrent", AllowLocal: true, APIKey: "Cookie: " + tdCookie, SiteAgent: "Mozilla/5.0 Test"})
	for _, q := range []Query{{Title: "Ocean's Eleven", Year: 2001}, {feed: true}} {
		items, err := c.Search(context.Background(), q)
		if err != nil || len(items) != 2 || items[0].Title != "Ocean's Eleven 2001 1080p" {
			t.Fatalf("%+v: items %v err %v", q, items, err)
		}
		if strings.Contains(items[0].Link, "secretpass") || !strings.HasSuffix(items[0].Link, ".torrent") {
			t.Fatalf("link %q", items[0].Link)
		}
	}
	ref := int64(7)
	src := domain.Source{URL: "https://www.torrentday.com", SecretRef: &ref, Extra: map[string]string{extraSiteKind: "torrentday", extraSiteAgent: "UA"}}
	h, err := FileHeader(context.Background(), src, tdSecrets{7: tdCookie})
	if err != nil || h.Get("Cookie") != tdCookie || h.Get("User-Agent") != "UA" {
		t.Fatalf("file header %v err %v", h, err)
	}
}
