package sites

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The pages below have the shape of sous-titres.eu's search, show and movie
// pages (rows are <a class="subList"> links to download/<id>/<file>.zip with an
// episodenum span, flag images with alt="fr" or alt="en", and a team span).
// Titles, ids and subtitle text are made up.

const stSearch = `<html><body><form action="/search.html" method="get"><input name="q"/></form><ul>
<li class="serie exact"><a href="series/night_watchers.html" class="icone"><img alt="Night Watchers"/></a>
 <h3><a href="series/night_watchers.html">Night Watchers</a></h3></li>
<li class="serie approchant"><h3><a href="series/night_watchers_origins.html">Night Watchers: Origins</a></h3></li>
<li class="film exact"><h3><a href="films/paper_moon_city.html">Paper Moon City (1987)<span> - La Ville de papier</span></a></h3></li>
<li class="film approchant"><h3><a href="films/paper_moon_city_2.html">Paper Moon City (1999)</a></h3></li>
<li><h3><a href="https://elsewhere.example/series/night_watchers.html">Night Watchers</a></h3></li>
</ul></body></html>`

func stRowHTML(link, num, flags, file, team string) string {
	s := `<a href="` + link + `" class="subList"><span class="episodenum">` + num + `</span><span class="lang">`
	for _, f := range strings.Split(flags, ",") {
		s += `<img src="../img/` + f + `.jpg" alt="` + f + `" title="` + f + `" /> `
	}
	return s + `</span><span class="filenameSerie">` + file + `</span><span class="team">` + team + `&nbsp;</span><span class="update">01/02/24</span></a>`
}

var stShow = `<html><body><div id="saisons-content">
<div id="saison-3" class="saison">` +
	stRowHTML("download/aaaaaa1/Night.Watchers.3x08.FR.ABC.zip", "3&times;08", "fr", "Night.Watchers.3x08.FR.ABC.zip", "ABC") + `</div>
<div id="saison-4" class="saison">` +
	stRowHTML("download/bbbbbb2/Night.Watchers.401%40406.WEB.Z2.HMAX.FR.zip", "4&times;01", "fr", "Night.Watchers.401@406.WEB.Z2.HMAX.FR.zip", "Z2") +
	stRowHTML("download/cccccc3/Night.Watchers.S04.ENFR.SW.zip", "S4", "en,fr", "Night.Watchers.S04.ENFR.SW.zip", "La Fabrique") +
	stRowHTML("download/dddddd4/Night.Watchers.4x09.FR.XYZ.zip", "4&times;09", "fr", "Night.Watchers.4x09.FR.XYZ.zip", "XYZ") +
	stRowHTML("https://elsewhere.example/series/download/eeeeee5/Night.Watchers.4x03.zip", "4&times;03", "fr", "x.zip", "bad") +
	`</div></div></body></html>`

var stFilm = `<html><body><div id="film-content">` +
	stRowHTML("download/ffffff6/Paper.Moon.City.(1987).RFT.zip", "RFT", "fr", "Paper.Moon.City.(1987).RFT.zip", "") + `</div></body></html>`

func stServer(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	zips := map[string][]byte{
		"/series/download/bbbbbb2/Night.Watchers.401@406.WEB.Z2.HMAX.FR.zip": tlZip(t, map[string]string{
			"Night.Watchers.4x01.srt": "1\n00:00:01,000 --> 00:00:02,000\nun\n",
			"Night.Watchers.4x03.srt": "1\n00:00:01,000 --> 00:00:02,000\ntrois\n",
			"Night.Watchers.4x06.srt": "1\n00:00:01,000 --> 00:00:02,000\nsix\n",
		}, "Night.Watchers.4x01.srt", "Night.Watchers.4x03.srt", "Night.Watchers.4x06.srt"),
		"/series/download/cccccc3/Night.Watchers.S04.ENFR.SW.zip": tlZip(t, map[string]string{
			"Night.Watchers.S04E03.VO.srt": "1\n00:00:01,000 --> 00:00:02,000\nthree\n",
			"Night.Watchers.S04E03.VF.srt": "1\n00:00:01,000 --> 00:00:02,000\ntrois VF\n",
			"Night.Watchers.S04E04.VF.srt": "1\n00:00:01,000 --> 00:00:02,000\nquatre\n",
		}, "Night.Watchers.S04E03.VO.srt", "Night.Watchers.S04E03.VF.srt", "Night.Watchers.S04E04.VF.srt"),
		"/films/download/ffffff6/Paper.Moon.City.(1987).RFT.zip": tlZip(t, map[string]string{"Paper.Moon.City.srt": "1\n00:00:01,000 --> 00:00:02,000\nfilm\n"}, "Paper.Moon.City.srt"),
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		switch {
		case r.URL.Path == "/search.html":
			_, _ = w.Write([]byte(stSearch))
		case r.URL.Path == "/series/night_watchers.html":
			_, _ = w.Write([]byte(stShow))
		case r.URL.Path == "/films/paper_moon_city.html":
			_, _ = w.Write([]byte(stFilm))
		case zips[r.URL.Path] != nil:
			w.Header().Set("Content-Type", "application/force-download")
			_, _ = w.Write(zips[r.URL.Path])
		default:
			http.NotFound(w, r)
		}
	}))
}

func stSite(t *testing.T, url string) Site {
	t.Helper()
	old := stMinGap
	stMinGap = 0
	t.Cleanup(func() { stMinGap = old })
	s, err := New("soustitreseu", cfg(url))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func stText(t *testing.T, z []byte) (string, string) {
	t.Helper()
	names := tlZipNames(t, z)
	if len(names) != 1 {
		t.Fatalf("zip holds %v, want one file", names)
	}
	return names[0], string(z)
}

func TestSousTitresEUEpisodeFromRangeAndPack(t *testing.T) {
	var calls atomic.Int32
	srv := stServer(t, &calls)
	defer srv.Close()
	s := stSite(t, srv.URL)
	ctx := context.Background()
	q := Query{Kind: "episode", Title: "Night Watchers", Season: 4, Episode: 3, Languages: []string{"fr", "en"}}
	got, err := s.Search(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	// The 401@406 range (fr) and the S4 pack (en and fr); not 3x08, not 4x09, not the off-site row.
	var keys []string
	for _, c := range got {
		keys = append(keys, c.Language+" "+c.ReleaseNames[0])
		if c.Season != 4 || c.Episode != 3 || c.Link == "" {
			t.Fatalf("bad candidate %+v", c)
		}
	}
	want := "fr Night.Watchers.401@406.WEB.Z2.HMAX.FR|en Night.Watchers.S04.ENFR.SW|fr Night.Watchers.S04.ENFR.SW"
	if strings.Join(keys, "|") != want {
		t.Fatalf("got %q\nwant %q", strings.Join(keys, "|"), want)
	}
	if got[0].Uploader != "Z2" {
		t.Fatalf("team = %q", got[0].Uploader)
	}
	for i, wantName := range []string{"Night.Watchers.4x03.srt", "Night.Watchers.S04E03.VO.srt", "Night.Watchers.S04E03.VF.srt"} {
		z, err := s.Download(ctx, got[i])
		if err != nil {
			t.Fatalf("download %d: %v", i, err)
		}
		if name, _ := stText(t, z); name != wantName {
			t.Fatalf("download %d picked %q, want %q", i, name, wantName)
		}
	}
	// A second search reuses the show page it found: no new search page call.
	before := calls.Load()
	if _, err := s.Search(ctx, q); err != nil {
		t.Fatal(err)
	}
	if n := calls.Load() - before; n != 1 {
		t.Fatalf("second search made %d calls, want 1 (the show page)", n)
	}
	// An episode the range and pack do not hold.
	q.Episode = 7
	got, err = s.Search(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		if _, err := s.Download(ctx, c); err == nil {
			t.Fatalf("download of %s for 4x07 should fail: the zip has no such episode", c.ReleaseNames[0])
		}
	}
}

func TestSousTitresEUMovie(t *testing.T) {
	srv := stServer(t, nil)
	defer srv.Close()
	s := stSite(t, srv.URL)
	// The site lists the movie a year off the real release; 1999 is another movie.
	got, err := s.Search(context.Background(), Query{Kind: "movie", Title: "Paper Moon City", Year: 1988, Languages: []string{"fr"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Language != "fr" || got[0].ReleaseNames[0] != "Paper.Moon.City.(1987).RFT" {
		t.Fatalf("got %+v", got)
	}
	z, err := s.Download(context.Background(), got[0])
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := stText(t, z); name != "Paper.Moon.City.srt" {
		t.Fatalf("picked %q", name)
	}
}

func TestSousTitresEUAsksNothingItCannotAnswer(t *testing.T) {
	var calls atomic.Int32
	srv := stServer(t, &calls)
	defer srv.Close()
	s := stSite(t, srv.URL)
	for _, q := range []Query{
		{Kind: "episode", Title: "Night Watchers", Season: 4, Episode: 3, Languages: []string{"de"}}, // no German here
		{Kind: "episode", Title: "Night Watchers", Season: 0, Episode: 3, Languages: []string{"fr"}},
		{Kind: "movie", Title: " ", Languages: []string{"fr"}},
		{Kind: "track", Title: "Night Watchers", Languages: []string{"fr"}},
	} {
		if got, err := s.Search(context.Background(), q); err != nil || len(got) != 0 {
			t.Fatalf("%+v: got %v, %v", q, got, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("made %d calls for searches it cannot answer", calls.Load())
	}
	// Unknown title: nothing, and no error.
	if got, err := s.Search(context.Background(), Query{Kind: "movie", Title: "No Such Film", Languages: []string{"fr"}}); err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestSousTitresEURefusesForeignKeys(t *testing.T) {
	s := stSite(t, "http://127.0.0.1:1")
	for _, key := range []string{
		"", "/series/download/aaaaaa1/x.zip", "/series/download/aaaaaa1/x.zip#de", "/series/download/../../etc/passwd.zip#fr",
		"https://elsewhere.example/series/download/aaaaaa1/x.zip#fr", "/other/download/aaaaaa1/x.zip#fr",
	} {
		if _, err := s.Download(context.Background(), Candidate{Key: key}); err == nil {
			t.Fatalf("key %q was followed", key)
		}
	}
}

func TestSousTitresEUPickLimits(t *testing.T) {
	files := map[string]string{}
	var order []string
	for i := 0; i <= tlMaxFiles; i++ {
		n := "f" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + ".srt"
		n = strings.Replace(n, ".srt", "."+string(rune('0'+i%10))+string(rune('0'+i/10%10))+string(rune('0'+i/100))+".srt", 1)
		files[n] = "x"
		order = append(order, n)
	}
	if _, err := stPick(tlZip(t, files, order...), 1, 1, "fr"); err == nil {
		t.Fatal("a zip with too many files was read")
	}
	if _, err := stPick([]byte("not a zip"), 0, 0, "fr"); err == nil {
		t.Fatal("not a zip was read")
	}
	only := tlZip(t, map[string]string{"readme.txt": "hi"}, "readme.txt")
	if _, err := stPick(only, 0, 0, "fr"); err == nil {
		t.Fatal("a zip with no subtitle was read")
	}
}

func TestSousTitresEUKnown(t *testing.T) {
	k, ok := KindOf("soustitreseu")
	if !ok || !k.Movies || !k.Shows || k.NeedsAccount || k.Later || k.DefaultURL != "https://www.sous-titres.eu" {
		t.Fatalf("kind = %+v, %v", k, ok)
	}
}
