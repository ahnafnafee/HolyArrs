package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
)

// gazelleCardJSON is a made-up Gazelle music site, the shape of a real card.
const gazelleCardJSON = `{"format":2,"id":"madeupmusic","name":"MadeUpMusic","about":"Experimental. Made-up Gazelle test site.","languages":["en"],"kinds":["music"],"private":true,
"addresses":["https://madeup.test"],"sign_in":{"type":"key"},"pacing":{"gap_ms":3000,"per_hour":60,"timeout_ms":30000},
"search":{"path":"/ajax.php?action=browse&searchstr={text}","headers":{"Authorization":"token {key}","Accept":"application/json"}},
"latest":{"path":"/ajax.php?action=browse","headers":{"Authorization":"token {key}"}},
"reader":{"type":"json","items":"response.results.*.torrents","error_from":"error","utc_offset":8,"fields":{
"title":"{^artist} - {^groupName} ({^groupYear}) [{format} {encoding}] [{media}]",
"link":"/ajax.php?action=download&id={torrentId}","id":"torrentId","size":"size","seeders":"seeders","leechers":"leechers","date":"time",
"free":{"template":"{isFreeleech} {isPersonalFreeleech} {isNeutralLeech} {isFreeload}","re":"(true)"}},
"signed_out_if":["bad credentials"]},"maintainers":["test"]}`

const gazelleAnswer = `{"status":"success","response":{"pages":1,"results":[
{"groupId":1,"artist":"AC&#47;DC","groupName":"Rock &amp; Roll","groupYear":1980,"torrents":[
{"torrentId":11,"format":"FLAC","encoding":"Lossless","media":"CD","size":"1000","seeders":"3","leechers":1,"time":"2026-01-02 12:00:00","isFreeleech":false,"isPersonalFreeleech":true},
{"torrentId":12,"format":"MP3","encoding":"320","media":"WEB","size":900,"seeders":2,"leechers":0,"time":"2026-01-02 12:00:00","isFreeleech":false}]},
{"groupId":2,"groupName":"An app","torrents":null},
{"groupId":3,"groupName":"A book"}]}}`

func gazelleCard(t *testing.T) *cards.Card {
	t.Helper()
	c, err := cards.Parse([]byte(gazelleCardJSON))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func gazelleSearch(t *testing.T, answer string) ([]Item, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token secretkey" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	c := New(Config{URL: srv.URL, Format: "site", Site: "madeupmusic", Protocol: "torrent", AllowLocal: true, APIKey: "secretkey"})
	return c.cardSearch(context.Background(), gazelleCard(t), srv.URL, Query{Music: true, Artist: "AC/DC", Album: "Rock"})
}

func TestGazelleCardReads(t *testing.T) {
	t.Parallel()
	items, err := gazelleSearch(t, gazelleAnswer)
	if err != nil || len(items) != 2 {
		t.Fatalf("%v %v", items, err)
	}
	a, b := items[0], items[1]
	if a.Title != "AC/DC - Rock & Roll (1980) [FLAC Lossless] [CD]" || a.GUID != "11" || a.Size != 1000 || *a.Seeders != 3 || *a.Peers != 4 {
		t.Fatalf("%+v", a)
	}
	if !a.Freeleech || b.Freeleech {
		t.Fatalf("freeleech %v %v", a.Freeleech, b.Freeleech)
	}
	if got := a.Published.Format("2006-01-02 15:04"); got != "2026-01-02 04:00" {
		t.Fatalf("time %s", got)
	}
}

// A failure that comes with status 200 is never "nothing found", and the
// site's own reason is shown without the key.
func TestGazelleCardShowsTheSitesReason(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]string{
		`{"status":"failure","error":"Rate limit exceeded"}`:             "MadeUpMusic says: Rate limit exceeded",
		`{"status":"failure","error":"no such secretkey","response":{}}`: "MadeUpMusic says: no such [hidden]",
		`{"status":"failure","error":"bad credentials"}`:                 "MadeUpMusic refused your API key; check it on the site and paste it again",
		`{"status":"failure"}`:                                           "MadeUpMusic answered with something that is not its result list",
	} {
		var se *Error
		_, err := gazelleSearch(t, answer)
		if !errors.As(err, &se) || se.Msg != want {
			t.Errorf("%s: %v", answer, err)
		}
	}
	if items, err := gazelleSearch(t, `{"status":"success","response":{"results":[]}}`); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
}

// The reason is the site's text: one short line.
func TestGazelleReasonIsShort(t *testing.T) {
	t.Parallel()
	var se *Error
	_, err := gazelleSearch(t, `{"error":"a\n\n b `+strings.Repeat("é", 500)+`"}`)
	if !errors.As(err, &se) || !strings.HasPrefix(se.Msg, "MadeUpMusic says: a b é") || len([]rune(se.Msg)) > 200 || strings.Contains(se.Msg, "�") {
		t.Fatal(err)
	}
}

// A card's own key header goes with the file, and only that header.
func TestKeyCardFileHeader(t *testing.T) {
	restore := cards.UseForTest(map[string]*cards.Card{"madeupmusic": gazelleCard(t)})
	defer restore()
	ref := int64(1)
	src := domain.Source{Format: "site", URL: "https://madeup.test", Extra: map[string]string{extraSiteKind: "madeupmusic"}, SecretRef: &ref}
	h, err := FileHeader(context.Background(), src, fakeSecrets{1: " secretkey "})
	if err != nil || len(h) != 1 || h.Get("Authorization") != "token secretkey" {
		t.Fatalf("%v %v", h, err)
	}
}

// The new reader keys need format 2, so older versions skip such a card.
func TestGazelleKeysNeedFormat2(t *testing.T) {
	t.Parallel()
	one := strings.Replace(gazelleCardJSON, `"format":2`, `"format":1`, 1)
	if _, err := cards.Parse([]byte(one)); err == nil {
		t.Fatal("format 1 accepted")
	}
}

// A release that holds the sign-in words is a release, and marks that all say
// no are not freeleech.
func TestGazelleTitleIsNotASignOut(t *testing.T) {
	t.Parallel()
	items, err := gazelleSearch(t, `{"status":"success","response":{"results":[{"groupName":"bad credentials","torrents":[
{"torrentId":1,"isFreeleech":false,"isPersonalFreeleech":false,"isNeutralLeech":false,"isFreeload":false}]}]}}`)
	if err != nil || len(items) != 1 || items[0].Freeleech {
		t.Fatal(items, err)
	}
}

// A page that is not JSON, such as the sign-in page, is still recognised.
func TestGazelleSignInPage(t *testing.T) {
	t.Parallel()
	var se *Error
	_, err := gazelleSearch(t, `<html>bad credentials</html>`)
	if !errors.As(err, &se) || se.Kind != KindLoginRefused {
		t.Fatal(err)
	}
}

// Only whole escapes are read: a name such as Salt&section stays as written.
func TestGazelleNamesKeepABareAmpersand(t *testing.T) {
	t.Parallel()
	items, err := gazelleSearch(t, `{"response":{"results":[{"artist":"Salt&section","groupName":"Hide&copy &amp; Seek","torrents":[{"torrentId":1}]}]}}`)
	if err != nil || len(items) != 1 || !strings.HasPrefix(items[0].Title, "Salt&section - Hide&copy & Seek") {
		t.Fatal(items, err)
	}
}
