package hooks

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func detailsPlugin(t *testing.T, answer map[string]any) *Registry {
	t.Helper()
	b := newTestBroker(map[string][]string{"emby": {"sources.metadata"}})
	r := NewRegistry(b)
	stub(t, b, "emby", Metadata, func(j Job) Answer {
		raw, _ := json.Marshal(answer)
		return Answer{Data: raw}
	})
	return r
}

func TestPluginDetailsTable(t *testing.T) {
	asked := map[string]string{"tmdb": "438631", "imdb": "tt1160419"}
	good := map[string]any{
		"ids":      map[string]string{"tmdb": "438631"},
		"overview": "A long desert story.",
		"genres":   []string{"Sci-Fi"},
		"people": []map[string]any{
			{"name": "Ana Reyes", "role": "actor", "character": "Lead", "profile": "http://10.0.0.5/p.jpg", "id": "9"},
			{"name": "Bo Lin", "role": "producer"},
			{"name": "<b>x</b>", "role": "actor"},
		},
	}
	cases := []struct {
		name   string
		answer map[string]any
		ok     bool
	}{
		{"exact tmdb match", good, true},
		{"match by imdb alone", map[string]any{"ids": map[string]string{"imdb": "TT1160419"}, "overview": "x"}, true},
		{"tmdb conflict", map[string]any{"ids": map[string]string{"tmdb": "1"}, "overview": "x"}, false},
		{"one id matches, another conflicts", map[string]any{"ids": map[string]string{"tmdb": "438631", "imdb": "tt9"}, "overview": "x"}, false},
		{"no ids in the answer", map[string]any{"overview": "x"}, false},
		{"ids the library does not hold", map[string]any{"ids": map[string]string{"tvdb": "5"}, "overview": "x"}, false},
		{"markup in every text", map[string]any{"ids": map[string]string{"tmdb": "438631"}, "overview": "<script>"}, false},
		{"nothing to show", map[string]any{"ids": map[string]string{"tmdb": "438631"}}, false},
	}
	for _, c := range cases {
		got, ok := detailsPlugin(t, c.answer).PluginDetails(context.Background(), "movie", asked)
		if ok != c.ok {
			t.Errorf("%s: ok=%v want %v (%+v)", c.name, ok, c.ok, got)
		}
	}
	got, _ := detailsPlugin(t, good).PluginDetails(context.Background(), "movie", asked)
	if len(got.People) != 1 || got.People[0].Profile != "" || got.People[0].ID != "" || got.Overview == "" {
		t.Errorf("people must be cleaned of links and ids, bad ones dropped: %+v", got)
	}
}

func TestPluginDetailsNoProviderOrHugeText(t *testing.T) {
	r := NewRegistry(newTestBroker(nil))
	if _, ok := r.PluginDetails(context.Background(), "movie", map[string]string{"tmdb": "1"}); ok {
		t.Error("no plugin: nothing to use")
	}
	huge := map[string]any{"ids": map[string]string{"tmdb": "1"}, "overview": strings.Repeat("a", maxOverview+1), "tagline": "short"}
	got, ok := detailsPlugin(t, huge).PluginDetails(context.Background(), "movie", map[string]string{"tmdb": "1"})
	if !ok || got.Overview != "" || got.Tagline != "short" {
		t.Errorf("an overlong overview is dropped, the rest kept: %+v %v", got, ok)
	}
}

func TestPluginDetailsMissIsRememberedBriefly(t *testing.T) {
	asked := 0
	b := newTestBroker(map[string][]string{"emby": {"sources.metadata"}})
	r := NewRegistry(b)
	stub(t, b, "emby", Metadata, func(j Job) Answer {
		asked++
		return Answer{Error: "not on this server"}
	})
	ids := map[string]string{"tmdb": "7"}
	for range 3 {
		if _, ok := r.PluginDetails(context.Background(), "movie", ids); ok {
			t.Fatal("nothing to use")
		}
	}
	if asked != 1 {
		t.Errorf("a miss is asked again within a minute: %d asks", asked)
	}
	r.detailsMissed.Store("movie|7", time.Now().Add(-detailsRetry))
	r.PluginDetails(context.Background(), "movie", ids)
	if asked != 2 {
		t.Errorf("after the minute it is asked again: %d asks", asked)
	}
}
