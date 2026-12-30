package discover

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// noImages lists no images and counts every outside call.
type noImages struct {
	*metadata.Static
	calls atomic.Int32
}

func (n *noImages) CardImages(context.Context, string, string, string) (metadata.CardImages, error) {
	n.calls.Add(1)
	return metadata.CardImages{}, nil
}

// Wide card art: picked once per title and language, kept in card_art,
// read on page answers without going outside, and not fetched again while fresh.
func TestCardArtCached(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	f := &noImages{Static: metadata.Lab()}
	c := &CardArt{Store: func() *database.Store { return s }, Metadata: func() metadata.Provider { return f }, Gap: time.Millisecond}
	ctx := context.Background()
	pool := &engine.Pool{Rows: []engine.Row{{Items: []engine.Item{{Kind: "movie", TMDBID: "7", Backdrop: "b.jpg"}, {Kind: "artist", TMDBID: "9"}}}}}
	wait := func() {
		for i := 0; i < 500; i++ {
			if !c.Running() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("card art filler did not finish")
	}
	c.QueuePool(ctx, pool)
	wait()
	if c.Fetched() != 1 {
		t.Fatalf("one image list call expected, got %d", c.Fetched())
	}
	c.QueuePool(ctx, pool)
	wait()
	if c.Fetched() != 1 {
		t.Fatalf("a fresh pick was fetched again: %d calls", c.Fetched())
	}
	before := f.calls.Load()
	items := []ItemView{{DiscoverItem: metadata.DiscoverItem{Kind: "movie", TMDBID: "7"}}}
	c.Fill(httptest.NewRequest("GET", "/x", nil), items)
	if f.calls.Load() != before {
		t.Fatal("filling a page answer went outside")
	}
	// The fake lists no images: the pick keeps the known backdrop (name variant).
	if items[0].Art != "b.jpg" || items[0].Logo != "" || items[0].HasTitle {
		t.Fatalf("pick: %+v", items[0].CardArt)
	}
}

type langImages struct {
	*metadata.Static
	mu    sync.Mutex
	langs []string
}

func (l *langImages) CardImages(_ context.Context, _, _, lang string) (metadata.CardImages, error) {
	l.mu.Lock()
	l.langs = append(l.langs, lang)
	l.mu.Unlock()
	en, zh := "en", "zh"
	cn := "CN"
	return metadata.CardImages{
		Backdrops: []metadata.CardImage{{Path: "https://image.tmdb.org/t/p/w780/clean.jpg"}},
		Logos: []metadata.CardImage{
			{Path: "https://image.tmdb.org/t/p/w500/en.png", Lang: &en, Vote: 5},
			{Path: "https://image.tmdb.org/t/p/w500/zh.png", Lang: &zh, Country: &cn, Vote: 3},
		},
	}, nil
}

// Library and Lookup must still queue the requested language when only the
// English fallback row exists in card_art.
func TestCardArtQueuesMissingLanguageWhenEnglishCached(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	f := &langImages{Static: metadata.Lab()}
	c := &CardArt{Store: func() *database.Store { return s }, Metadata: func() metadata.Provider { return f }, Gap: time.Millisecond}
	wait := func() {
		for i := 0; i < 500; i++ {
			if !c.Running() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("card art filler did not finish")
	}

	// Pre-populate English picks for movie 7 (Library) and movie 8 (Lookup).
	enReq := httptest.NewRequest(http.MethodGet, "/", nil)
	c.Lookup(enReq, "movie", map[string]string{"7": "b7.jpg", "8": "b8.jpg"})
	wait()

	zhReq := httptest.NewRequest(http.MethodGet, "/", nil)
	zhReq.Header.Set("X-HolyArrs-Language", "zh-cn")

	// Library serves the English fallback immediately and queues zh-cn.
	titles := []mediafiles.Title{{Kind: "movie", SourceIDs: map[string]string{"tmdb": "7"}, Backdrop: "b7.jpg"}}
	firstLib := c.Library(zhReq, titles)
	if firstLib["movie:7"].Logo != "https://image.tmdb.org/t/p/w500/en.png" {
		t.Fatalf("first Library pick %+v, want English fallback", firstLib["movie:7"])
	}
	wait()
	secondLib := c.Library(zhReq, titles)
	if secondLib["movie:7"].Logo != "https://image.tmdb.org/t/p/w500/zh.png" {
		t.Fatalf("second Library pick %+v, want zh-cn logo", secondLib["movie:7"])
	}

	// Lookup also queues zh-cn when only English is cached.
	firstLookup := c.Lookup(zhReq, "movie", map[string]string{"8": "b8.jpg"})
	if firstLookup["8"].Logo != "https://image.tmdb.org/t/p/w500/en.png" {
		t.Fatalf("first Lookup pick %+v, want English fallback", firstLookup["8"])
	}
	wait()
	secondLookup := c.Lookup(zhReq, "movie", map[string]string{"8": "b8.jpg"})
	if secondLookup["8"].Logo != "https://image.tmdb.org/t/p/w500/zh.png" {
		t.Fatalf("second Lookup pick %+v, want zh-cn logo", secondLookup["8"])
	}
	f.mu.Lock()
	askedZh := slices.Contains(f.langs, "zh-cn")
	f.mu.Unlock()
	if !askedZh {
		t.Fatalf("CardImages never asked for zh-cn: %v", f.langs)
	}

	// Expired picks for the requested language are re-queued while still serving the stored row.
	staleAt := database.FormatTime(time.Now().UTC().Add(-(CardArtTTL + time.Hour)))
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE card_art SET logo = 'https://image.tmdb.org/t/p/w500/old.png', fetched_at = ? WHERE kind = 'movie' AND tmdb_id = '7' AND lang = 'zh-cn'`, staleAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	staleLib := c.Library(zhReq, titles)
	if staleLib["movie:7"].Logo != "https://image.tmdb.org/t/p/w500/old.png" {
		t.Fatalf("stale Library pick %+v, want old logo before refresh", staleLib["movie:7"])
	}
	wait()
	refreshedLib := c.Library(zhReq, titles)
	if refreshedLib["movie:7"].Logo != "https://image.tmdb.org/t/p/w500/zh.png" {
		t.Fatalf("refreshed Library pick %+v, want zh-cn logo after stale requeue", refreshedLib["movie:7"])
	}
}

func TestApplyLibraryCardArtEdgeCases(t *testing.T) {
	t.Parallel()
	pick := metadata.CardArt{Art: "clean-bg.jpg", Logo: "zh-logo.png"}
	for name, c := range map[string]struct {
		in       TitleView
		pick     metadata.CardArt
		bg, logo string
	}{
		"the Library's backdrop stays":        {TitleView{Kind: "movie", Backdrop: "own-bg.jpg", Logo: "en-logo.png"}, pick, "own-bg.jpg", "zh-logo.png"},
		"a media server picture stays":        {TitleView{Kind: "show", Backdrop: "/api/v1/artwork/ab12.jpg"}, pick, "/api/v1/artwork/ab12.jpg", "zh-logo.png"},
		"no backdrop takes the pick":          {TitleView{Kind: "movie", Logo: "en-logo.png"}, pick, "clean-bg.jpg", "zh-logo.png"},
		"a titled pick is not a backdrop":     {TitleView{Kind: "movie"}, metadata.CardArt{Art: "titled.jpg", HasTitle: true}, "", ""},
		"a custom name keeps its logo":        {TitleView{Kind: "movie", CustomName: true, Logo: "keep.png"}, pick, "clean-bg.jpg", "keep.png"},
		"a language without art changes none": {TitleView{Kind: "movie", Backdrop: "own-bg.jpg", Logo: "en-logo.png"}, metadata.CardArt{}, "own-bg.jpg", "en-logo.png"},
		"an artist is left alone":             {TitleView{Kind: "artist", Backdrop: "own-bg.jpg", Logo: "band.png"}, pick, "own-bg.jpg", "band.png"},
	} {
		v := c.in
		ApplyLibraryCardArt(&v, c.pick)
		if v.Backdrop != c.bg || v.Logo != c.logo {
			t.Errorf("%s: backdrop %q logo %q, want %q and %q", name, v.Backdrop, v.Logo, c.bg, c.logo)
		}
	}
}

// English keeps the pictures the Library stored and asks only for a missing
// one; another language takes its own logo.
func TestLibraryViewFillerEnglishUnchanged(t *testing.T) {
	t.Parallel()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	now := database.FormatTime(time.Now().UTC())
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, id := range []string{"1", "2", "3"} {
			for _, lang := range []string{"en", "es"} {
				if _, err := tx.Exec(`INSERT INTO card_art (kind, tmdb_id, lang, art, logo, has_title, fetched_at) VALUES ('movie', ?, ?, 'pick-bg.jpg', ?, 0, ?)`, id, lang, lang+"-pick.png", now); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c := &CardArt{Store: func() *database.Store { return s }, Metadata: func() metadata.Provider { return metadata.Lab() }}
	ts := []mediafiles.Title{
		{Kind: "movie", SourceIDs: map[string]string{"tmdb": "1"}, Backdrop: "own-bg.jpg", Logo: "own.png"},
		{Kind: "movie", SourceIDs: map[string]string{"tmdb": "2"}, Logo: "own.png"},
		{Kind: "movie", SourceIDs: map[string]string{"tmdb": "3"}, Backdrop: "own-bg.jpg"},
		{Kind: "artist", Backdrop: "own-bg.jpg", Logo: "own.png"},
	}
	for lang, want := range map[string][][2]string{
		"en": {{"own-bg.jpg", "own.png"}, {"pick-bg.jpg", "own.png"}, {"own-bg.jpg", "en-pick.png"}, {"own-bg.jpg", "own.png"}},
		"es": {{"own-bg.jpg", "es-pick.png"}, {"pick-bg.jpg", "es-pick.png"}, {"own-bg.jpg", "es-pick.png"}, {"own-bg.jpg", "own.png"}},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-HolyArrs-Language", lang)
		fill := LibraryViewFiller(r, metadata.Lab(), c, ts)
		for i, x := range ts {
			v := TitleView{Kind: x.Kind, Backdrop: x.Backdrop, Logo: x.Logo}
			fill(&v, x)
			if v.Backdrop != want[i][0] || v.Logo != want[i][1] {
				t.Errorf("%s title %d: backdrop %q logo %q, want %v", lang, i, v.Backdrop, v.Logo, want[i])
			}
		}
	}
	// Without card art (plain search before Explore is set up) nothing breaks.
	v := TitleView{Kind: "movie", Logo: "own.png"}
	LibraryViewFiller(httptest.NewRequest(http.MethodGet, "/", nil), nil, nil, ts)(&v, ts[1])
	if v.Logo != "own.png" {
		t.Errorf("logo %q without card art", v.Logo)
	}
}

// A title row in another language asks for that language's pictures even when
// the English ones were served; in English only bare cards are asked for.
func TestRowCardArtQueuesOtherLanguage(t *testing.T) {
	t.Parallel()
	for lang, want := range map[string][]string{"es": {"1", "2"}, "en": {"2"}} {
		var asked []string
		h := &Handlers{Deps: Deps{
			FillCardArt: func(_ *http.Request, items []ItemView) { items[0].CardArt.Logo = "en-pick.png" },
			QueueCardItems: func(_ context.Context, items []engine.Item) {
				for _, x := range items {
					asked = append(asked, x.TMDBID)
				}
			},
		}}
		items := make([]ItemView, 2)
		items[0].Kind, items[0].TMDBID = "movie", "1"
		items[1].Kind, items[1].TMDBID = "show", "2"
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("X-HolyArrs-Language", lang)
		h.rowCardArt(r, items)
		if !slices.Equal(asked, want) {
			t.Errorf("%s: asked for %v, want %v", lang, asked, want)
		}
	}
}
