package shows

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// germanText is a provider with German texts for one show.
type germanText struct {
	metadata.Static
	failSeason int
}

func (g germanText) SeasonText(_ context.Context, id string, season int, lang string) (map[int]metadata.TitleText, error) {
	if id != "100" || lang != "de" {
		return nil, nil
	}
	if season == g.failSeason {
		return nil, errors.New("TMDB down")
	}
	return map[int]metadata.TitleText{1: {Name: "Folge eins"}, 2: {Name: "Folge zwei"}}, nil
}

func (germanText) KeptText(_ context.Context, kind, id, lang string) (metadata.TitleText, bool) {
	if id == "100" && lang == "de" {
		return metadata.TitleText{Name: "Die Serie"}, true
	}
	return metadata.TitleText{}, id == "100"
}

func TestLocalizeEpisodes(t *testing.T) {
	s1, e2 := 1, 2
	view := func() []EpisodeView {
		return []EpisodeView{{Season: 1, Episode: 1, Name: "One"}, {Season: 1, Episode: 2, Name: "Two"}, {Season: 3, Episode: 9, Name: "Nine"}}
	}
	for _, c := range []struct {
		name, lang, tmdb string
		fail             int
		mod              func([]EpisodeView)
		want             []string
	}{
		{"english keeps", "en", "100", -1, nil, []string{"One", "Two", "Nine"}},
		{"german overlays what TMDB has", "de", "100", -1, nil, []string{"Folge eins", "Folge zwei", "Nine"}},
		{"failed season keeps English", "de", "100", 1, nil, []string{"One", "Two", "Nine"}},
		{"other show keeps", "de", "5", -1, nil, []string{"One", "Two", "Nine"}},
		{"chosen order maps by TMDB numbers", "de", "100", -1, func(v []EpisodeView) {
			v[2].Season, v[2].Episode, v[2].TMDBSeason, v[2].TMDBEpisode = 1, 1, &s1, &e2
		}, []string{"Folge eins", "Folge zwei", "Folge zwei"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Header.Set("X-HolyArrs-Language", c.lang)
			v := view()
			if c.mod != nil {
				c.mod(v)
			}
			localizeEpisodes(context.Background(), &germanText{failSeason: c.fail}, r, c.tmdb, v)
			for i, w := range c.want {
				if v[i].Name != w {
					t.Fatalf("%d: %q want %q", i, v[i].Name, w)
				}
			}
		})
	}
}

func TestLocalizeTitles(t *testing.T) {
	p := &EventPage{titles: map[int64]pageTitle{
		1: {name: "The Series", kind: "show", tmdb: "100", source: "tmdb"},
		2: {name: "Other", kind: "show", tmdb: "5", source: "tmdb"},
		3: {name: "Untrusted", kind: "show", tmdb: "100", source: "tvdb"},
	}}
	p.localizeTitles(context.Background(), &germanText{}, "en")
	if p.titles[1].name != "The Series" {
		t.Fatal("english changed")
	}
	p.localizeTitles(context.Background(), &germanText{}, "de")
	if p.titles[1].name != "Die Serie" || p.titles[2].name != "Other" || p.titles[3].name != "Untrusted" {
		t.Fatalf("%+v", p.titles)
	}
	p.localizeTitles(context.Background(), nil, "de")
}

// slowText answers season 2 only after the page stopped waiting.
type slowText struct{ germanText }

func (s *slowText) SeasonText(ctx context.Context, id string, season int, lang string) (map[int]metadata.TitleText, error) {
	if season == 2 {
		time.Sleep(200 * time.Millisecond)
	}
	return s.germanText.SeasonText(ctx, id, season, lang)
}

func TestLocalizeEpisodesWholeShowWaitsOnce(t *testing.T) {
	old := seasonWait
	seasonWait = 50 * time.Millisecond
	defer func() { seasonWait = old }()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-HolyArrs-Language", "de")
	v := []EpisodeView{{Season: 1, Episode: 1, Name: "One"}, {Season: 2, Episode: 1, Name: "Late"}}
	start := time.Now()
	localizeEpisodes(context.Background(), &slowText{}, r, "100", v)
	if time.Since(start) > 150*time.Millisecond {
		t.Fatal("waited for the slow season")
	}
	if v[0].Name != "Folge eins" || v[1].Name != "Late" {
		t.Fatalf("%+v", v)
	}
}

func TestLocalizeHistoryEpisodes(t *testing.T) {
	p := &EventPage{
		titles: map[int64]pageTitle{
			1: {name: "The Series", kind: "show", tmdb: "100", source: "tmdb"},
			3: {name: "Untrusted", kind: "show", tmdb: "100", source: "tvdb"},
		},
		slots: map[int64]pageSlot{
			10: {title: 1, line: downloadsLine(1, 2, "Two")},
			11: {title: 3, line: downloadsLine(1, 2, "Two")},
			12: {title: 1, isTrack: true, line: downloadsLine(1, 1, "Track")},
		},
		items:     map[int64]downloadsLineT{20: downloadsLine(1, 1, "One")},
		itemTitle: map[int64]int64{20: 1},
	}
	p.localizeTitles(context.Background(), &germanText{}, "en")
	if p.slots[10].line.Name != "Two" {
		t.Fatal("english changed")
	}
	p.localizeTitles(context.Background(), &germanText{}, "de")
	if p.slots[10].line.Name != "Folge zwei" || p.slots[11].line.Name != "Two" || p.slots[12].line.Name != "Track" || p.items[20].Name != "Folge eins" {
		t.Fatalf("%+v %+v", p.slots, p.items)
	}
}

// countText counts season asks.
type countText struct {
	germanText
	mu sync.Mutex
	n  int
}

func (c *countText) SeasonText(ctx context.Context, id string, season int, lang string) (map[int]metadata.TitleText, error) {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	return c.germanText.SeasonText(ctx, id, season, lang)
}

func TestSeasonAsksJoinInflight(t *testing.T) {
	c := &countText{}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n := seasonNames(context.Background(), c, "100", "de", []int{1}); n[[2]int{1, 1}] != "Folge eins" {
				t.Error("missing name")
			}
		}()
	}
	wg.Wait()
	if c.n != 1 {
		t.Fatalf("asked %d times, want 1", c.n)
	}
}
