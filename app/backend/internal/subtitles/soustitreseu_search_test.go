package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
)

// The automatic search finds, scores and saves a sous-titres.eu subtitle by
// itself: a film's own zip, and the right episode out of a season zip.
func TestSearch_SousTitresEUSavesByItself(t *testing.T) {
	row := func(num, file string) string {
		return `<a href="download/aaaaaa1/` + file + `" class="subList"><span class="episodenum">` + num +
			`</span><span class="lang"><img src="../img/fr.jpg" alt="fr"/></span><span class="filenameSerie">` + file + `</span><span class="team">GRP</span></a>`
	}
	pack := func(files ...string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for i := 0; i < len(files); i += 2 {
			w, err := z.Create(files[i])
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\n" + files[i+1] + "\n"))
		}
		_ = z.Close()
		return b.Bytes()
	}
	const film, season = "The.Lantern.2010.1080p.BluRay.x264-GRP.zip", "Quiet.Harbour.S01.1080p.WEB.h264-GRP.zip"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search.html":
			_, _ = w.Write([]byte(`<ul><li class="film exact"><h3><a href="films/lantern.html">The Lantern (2010)</a></h3></li>
				<li class="serie exact"><h3><a href="series/harbour.html">Quiet Harbour</a></h3></li></ul>`))
		case "/films/lantern.html":
			_, _ = w.Write([]byte(row("BluRay", film)))
		case "/series/harbour.html":
			_, _ = w.Write([]byte(row("S1", season)))
		case "/films/download/aaaaaa1/" + film:
			_, _ = w.Write(pack("The.Lantern.2010.srt", "le film"))
		case "/series/download/aaaaaa1/" + season:
			_, _ = w.Write(pack("Quiet.Harbour.S01E01.srt", "un", "Quiet.Harbour.S01E02.srt", "deux", "Quiet.Harbour.S01E03.srt", "trois"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("HOLYARRS_FLAGS", startup.Lab)
	f, ctx := newFix(t), context.Background()
	if _, err := AddSite(ctx, f.st, nil, SiteInput{Kind: "soustitreseu", URL: srv.URL, AllowLocalNetwork: true,
		Limits: &SiteLimits{GapMS: 1, PerWindow: 1000, WindowSeconds: 3600}}, domain.System); err != nil {
		t.Fatal(err)
	}
	wishAll(t, f, Want{Language: "fr"})
	s := &Service{Store: f.st}
	for _, tc := range []struct {
		file       int64
		path, text string
	}{
		{f.movieFile, "The Lantern (2010)/The Lantern (2010) 1080p BluRay.fr.srt", "le film"},
		{f.ep1File, "Quiet Harbour (2019)/Season 01/Quiet Harbour - S01E02.fr.srt", "deux"},
	} {
		res, err := s.Search(ctx, tc.file, SearchOptions{}, domain.System)
		if err != nil || len(res.Outcomes) != 1 || res.Outcomes[0].Result != "saved" || res.Outcomes[0].Path != tc.path {
			t.Fatalf("%s: %+v %v", tc.path, res.Outcomes, err)
		}
		b, err := os.ReadFile(f.abs(tc.path))
		if err != nil || !strings.Contains(string(b), tc.text) {
			t.Fatalf("%s holds %q %v", tc.path, b, err)
		}
	}
}
