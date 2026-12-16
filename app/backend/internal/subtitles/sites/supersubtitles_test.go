package sites

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const ssMovieHTML = `<html><body><table>
<tr id="vilagit" style="background-color: #fff;">
  <td align="left">
    <table><tr><a href="index.php?fid=1"><img src="img/0.jpg"></a></tr></table>
  </td>
  <td align="center" class="lang"><small>Angol</small></td>
  <td align="left">
    <div class="magyar">Eredet</div>
    <div class="eredeti">Inception (2010) (NF.WEBRip, 1080p-HiDt)</div>
  </td>
  <td align="center">Mor Tuadh</td>
  <td align="center">2025-08-31</td>
  <td align="center">
    <a href="/index.php?action=letolt&amp;fnev=Inception.2010.NF.WEB-DL.en.srt&amp;felirat=1756650761"><img src="img/download.png"></a>
  </td>
</tr>
<tr id="vilagit" style="background-color: #ecf6fc;">
  <td align="left">
    <table><tr><a href="index.php?fid=2"><img src="img/0.jpg"></a></tr></table>
  </td>
  <td align="center" class="lang"><small>Magyar</small></td>
  <td align="left">
    <div class="magyar">Eredet (szinkronoshoz)</div>
    <div class="eredeti">Inception (2010) (1080p-BluRay)</div>
  </td>
  <td align="center">Fordito</td>
  <td align="center">2025-09-01</td>
  <td align="center">
    <a href="/index.php?action=letolt&amp;fnev=Inception.2010.hun.srt&amp;felirat=1728736777"><img src="img/download.png"></a>
  </td>
</tr>
<tr id="vilagit" style="background-color: #fff;">
  <td align="left"><table><tr></tr></table></td>
  <td align="center" class="lang"><small>Magyar</small></td>
  <td align="left">
    <div class="magyar">Másik film</div>
    <div class="eredeti">The Lone Ranger (2013) (1080p-EVO)</div>
  </td>
  <td align="center">Other</td>
  <td align="center">2024-01-01</td>
  <td align="center">
    <a href="/index.php?action=letolt&amp;fnev=Other.srt&amp;felirat=1380900336">dl</a>
  </td>
</tr>
</table></body></html>`

const ssShowHTML = `<html><body><table>
<tr id="vilagit">
  <td><table><tr></tr></table></td>
  <td class="lang"><small>Magyar</small></td>
  <td>
    <div class="magyar">Kilenc től hatig</div>
    <div class="eredeti">Nine to Six - 1x06 - Episode 6 (WEB.1080p-GRACE, AMZN.WEB-DL.1080p-playWEB)</div>
  </td>
  <td>Alice</td>
  <td>2026-12-10</td>
  <td><a href="/index.php?action=letolt&amp;fnev=Nine.to.Six.S01E06.hu.srt&amp;felirat=1796993048">dl</a></td>
</tr>
<tr id="vilagit">
  <td><table><tr></tr></table></td>
  <td class="lang"><small>Magyar</small></td>
  <td>
    <div class="magyar">Kilenc től hatig</div>
    <div class="eredeti">Nine to Six - 1x05 - Episode 5 (WEB.1080p-GRACE)</div>
  </td>
  <td>Alice</td>
  <td>2026-12-03</td>
  <td><a href="/index.php?action=letolt&amp;fnev=Nine.to.Six.S01E05.hu.srt&amp;felirat=1796993000">dl</a></td>
</tr>
<tr id="vilagit">
  <td><table><tr></tr></table></td>
  <td class="lang"><small>Angol</small></td>
  <td>
    <div class="magyar">Kilenc től hatig (1. évad)</div>
    <div class="eredeti">Nine to Six (Season 1) (ATVP.WEB-DL.1080p-NTb)</div>
  </td>
  <td>Bob</td>
  <td>2026-12-11</td>
  <td><a href="/index.php?action=letolt&amp;fnev=Nine.to.Six.S01.ENG.zip&amp;felirat=1796993100">dl</a></td>
</tr>
<tr id="vilagit">
  <td><table><tr></tr></table></td>
  <td class="lang"><small>Angol</small></td>
  <td>
    <div class="magyar">Kilenc től hatig (1. évad)</div>
    <div class="eredeti">Nine to Six (Season 1) (BDRip-RAR)</div>
  </td>
  <td>Carol</td>
  <td>2026-12-11</td>
  <td><a href="/index.php?action=letolt&amp;fnev=Nine.to.Six.S01.ENG.rar&amp;felirat=1796993101">dl</a></td>
</tr>
</table></body></html>`

func newTestSuperSubtitles(t *testing.T, srv *httptest.Server) Site {
	t.Helper()
	prev := ssMinGap
	ssMinGap = 0
	t.Cleanup(func() { ssMinGap = prev })
	s, err := New("supersubtitles", Config{Name: "SuperSubtitles", URL: srv.URL, AllowLocal: true, GapMS: 1})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSuperSubtitlesMovieSearchAndDownload(t *testing.T) {
	srtBody := "1\n00:00:01,000 --> 00:00:02,000\nHello\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("tab") == "film" && q.Get("search") == "Inception":
			_, _ = w.Write([]byte(ssMovieHTML))
		case q.Get("action") == "letolt" && q.Get("felirat") == "1756650761":
			_, _ = w.Write([]byte(srtBody))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	s := newTestSuperSubtitles(t, srv)
	got, err := s.Search(context.Background(), Query{
		Kind:      "movie",
		Title:     "Inception",
		Year:      2010,
		Languages: []string{"en", "hu"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 matching movie subtitles, got %d: %+v", len(got), got)
	}
	if got[0].Language != "en" || got[0].Forced || got[0].Uploader != "Mor Tuadh" || len(got[0].ReleaseNames) != 2 {
		t.Fatalf("unexpected first candidate: %+v", got[0])
	}
	if got[1].Language != "hu" || !got[1].Forced || got[1].Uploader != "Fordito" {
		t.Fatalf("expected forced Hungarian candidate, got: %+v", got[1])
	}
	data, err := s.Download(context.Background(), got[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != srtBody {
		t.Fatalf("unexpected download body: %q", string(data))
	}
}

func TestSuperSubtitlesEpisodeAndArchiveExtraction(t *testing.T) {
	ep5 := "1\n00:00:01,000 --> 00:00:02,000\nEp five\n"
	ep6 := "1\n00:00:01,000 --> 00:00:02,000\nEp six\n"
	packZip := tlZip(t, map[string]string{
		"Nine.to.Six.S01E05.srt": ep5,
		"Nine.to.Six.S01E06.srt": ep6,
	}, "Nine.to.Six.S01E05.srt", "Nine.to.Six.S01E06.srt")
	packRar := tlRar(
		[]string{"Nine.to.Six.S01E05.srt", "Nine.to.Six.S01E06.srt"},
		[][]byte{[]byte(ep5), []byte(ep6)},
	)

	var autoCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("action") == "autoname":
			autoCalls.Add(1)
			_, _ = w.Write([]byte(`[{"name":"Nine to Six (2026)","ID":"9123"}]`))
		case q.Get("sid") == "9123" && q.Get("evad") == "1" && q.Get("tab") == "all":
			_, _ = w.Write([]byte(ssShowHTML))
		case q.Get("action") == "letolt" && q.Get("felirat") == "1796993100":
			_, _ = w.Write(packZip)
		case q.Get("action") == "letolt" && q.Get("felirat") == "1796993101":
			_, _ = w.Write(packRar)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	s := newTestSuperSubtitles(t, srv)
	ctx := context.Background()
	got, err := s.Search(ctx, Query{
		Kind:      "episode",
		Title:     "Nine to Six",
		Year:      2026,
		Season:    1,
		Episode:   6,
		Languages: []string{"hu", "en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Episode 1x05 must be skipped; 1x06 + two Season 1 packs remain.
	if len(got) != 3 {
		t.Fatalf("expected 3 candidates (1x06 + 2 season packs), got %d: %+v", len(got), got)
	}
	// Repeat search should use cached show ID.
	if _, err := s.Search(ctx, Query{Kind: "episode", Title: "Nine to Six", Year: 2026, Season: 1, Episode: 6, Languages: []string{"en"}}); err != nil {
		t.Fatal(err)
	}
	if autoCalls.Load() != 1 {
		t.Fatalf("expected autoname to be cached (1 call), got %d", autoCalls.Load())
	}

	// Extract episode 6 from the zip pack.
	zipOut, err := s.Download(ctx, got[1])
	if err != nil {
		t.Fatal(err)
	}
	if names := tlZipNames(t, zipOut); len(names) != 1 || names[0] != "Nine.to.Six.S01E06.srt" {
		t.Fatalf("expected single ep6 srt from zip pack, got %v", names)
	}

	// Extract episode 6 from the rar pack.
	rarOut, err := s.Download(ctx, got[2])
	if err != nil {
		t.Fatal(err)
	}
	if names := tlZipNames(t, rarOut); len(names) != 1 || names[0] != "Nine.to.Six.S01E06.srt" {
		t.Fatalf("expected single ep6 srt from rar pack, got %v", names)
	}
}

func TestSuperSubtitlesDownloadGuards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>error</body></html>"))
	}))
	t.Cleanup(srv.Close)

	s := newTestSuperSubtitles(t, srv)
	ctx := context.Background()

	if _, err := s.Download(ctx, Candidate{Key: "../bad"}); err == nil {
		t.Fatal("expected non-numeric key to be rejected")
	}
	if _, err := s.Download(ctx, Candidate{Key: "12345"}); err == nil || !strings.Contains(err.Error(), "web page") {
		t.Fatalf("expected HTML response to be rejected, got: %v", err)
	}
}

// The site lists many films and some shows with their original title in
// brackets, like "Parasite (Gisaengchung) (2019)" or "Dark Angel (UK) (2016)".
func TestSuperSubtitlesNameWithOriginalTitle(t *testing.T) {
	for _, c := range []struct {
		site, title string
		want        bool
	}{
		{"Parasite (Gisaengchung)", "Parasite", true},
		{"Parasite (Gisaengchung)", "Gisaengchung", true},
		{"Amélie (Le fabuleux destin d'Amélie Poulain)", "Amélie", true},
		{"Bound by Honor (aka. Blood In Blood Out)", "Blood In Blood Out", true},
		{"Bound by Honor (aka. Blood In Blood Out)", "Bound by Honor", true},
		{"Dark Angel (UK)", "Dark Angel", true},
		{"Inception", "Inception", true},
		{"Inception - The Making of", "Inception", false},
		{"Parasite (Gisaengchung)", "Parasite Dolls", false},
		{"()", "", false},
	} {
		if got := ssNameMatches(c.site, c.title); got != c.want {
			t.Errorf("ssNameMatches(%q, %q) = %v, want %v", c.site, c.title, got, c.want)
		}
	}
	entries := []ssAutoEntry{{Name: "Dark Angel (2000)", ID: "1"}, {Name: "Dark Angel (UK) (2016)", ID: "2"}}
	if id := ssMatchShow(entries, "Dark Angel", 2016); id != "2" {
		t.Fatalf("show with a bracketed country picked %q, want 2", id)
	}
}

func TestSuperSubtitlesMovieWithOriginalTitle(t *testing.T) {
	page := strings.ReplaceAll(ssMovieHTML, "Inception (2010) (NF.WEBRip, 1080p-HiDt)", "Parasite (Gisaengchung) (2019) (BDRip-REGRET, 1080p-REGRET)")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(page)) }))
	defer srv.Close()
	got, err := newTestSuperSubtitles(t, srv).Search(context.Background(), Query{Kind: "movie", Title: "Parasite", Year: 2019, Languages: []string{"en"}})
	if err != nil || len(got) != 1 || got[0].Year != 2019 || len(got[0].ReleaseNames) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
}
