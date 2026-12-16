package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// fakeServer is a stub media server plugin answering each op with the
// raw JSON in answers; got keeps the payloads it was sent.
func fakeServer(t *testing.T, b *Broker, answers map[string]string, got map[string]string) {
	stub(t, b, "msplug", MediaServer, func(j Job) Answer {
		if got != nil {
			got[j.Op] = string(j.Payload)
		}
		a, ok := answers[j.Op]
		if !ok {
			return Answer{Error: "not supported"}
		}
		return Answer{Data: json.RawMessage(a)}
	})
}

func newServer(t *testing.T, answers map[string]string, got map[string]string) *PluginServer {
	b := newTestBroker(map[string][]string{"msplug": {"media-servers.provider"}})
	fakeServer(t, b, answers, got)
	return &PluginServer{Broker: b, Plugin: "msplug", Wait: time.Second}
}

func TestPluginServerOps(t *testing.T) {
	got := map[string]string{}
	s := newServer(t, map[string]string{
		"health":    `{"name":"Tofa","version":"2.1\nx"}`,
		"libraries": `[{"key":"m","title":"Films","kind":"movie","paths":["/media/films",""]},{"key":"x","kind":"photos"},{"key":"","kind":"show"}]`,
		"refresh":   `{"ok":true}`,
		"people":    `[{"id":"u1","name":"Ana"},{"id":"u1","name":"again"},{"id":"","name":"none"}]`,
		"item_link": `{"url":"https://tofa.example/item/9"}`,
		"watch_history": `{"plays":[
			{"account":"u1","account_name":"Ana","kind":"movie","ids":["tmdb:603","bad id"],"plays":3,"last_played":"2024-05-01"},
			{"account":"u1","kind":"episode","ids":["tvdb:100"],"season":1,"episode":2,"plays":0,"last_played":"2024-05-01T10:00:00Z"},
			{"account":"u1","kind":"episode","ids":["tvdb:100"],"season":-1,"episode":2},
			{"account":"u1","kind":"episode","ids":["tvdb:100"],"season":1,"episode":0},
			{"account":"","kind":"movie","ids":["tmdb:1"]},
			{"account":"u2","kind":"song","ids":["tmdb:1"]},
			{"account":"u2","kind":"movie","ids":["nope"]},
			{"account":"u2","kind":"movie","ids":["imdb:tt1"],"plays":999999999,"last_played":"3000-01-01"}
		],"next":"p2"}`,
	}, got)
	ctx := context.Background()

	if h, err := s.Health(ctx); err != nil || h != "Tofa 2.1 x" {
		t.Fatalf("health %q %v", h, err)
	}
	libs, err := s.Libraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].Key != "m" || len(libs[0].Paths) != 1 {
		t.Fatalf("libraries %+v %v", libs, err)
	}
	if err := s.Refresh(ctx, []mediaservers.Update{{Path: "/media/films/Dune (2021)", Change: mediaservers.Created, Kind: "movie"}}); err != nil {
		t.Fatal(err)
	}
	if want := `{"folders":[{"path":"/media/films/Dune (2021)","change":"Created","kind":"movie"}]}`; got["refresh"] != want {
		t.Fatalf("refresh payload %s", got["refresh"])
	}
	ps, err := s.People(ctx)
	if err != nil || len(ps) != 1 || ps[0].Name != "Ana" {
		t.Fatalf("people %+v %v", ps, err)
	}
	u, err := s.ItemLink(ctx, "movie", []string{"tmdb:603"})
	if err != nil || u != "https://tofa.example/item/9" {
		t.Fatalf("link %q %v", u, err)
	}
	if want := `{"ids":["tmdb:603"],"kind":"movie"}`; got["item_link"] != want {
		t.Fatalf("item_link payload %s", got["item_link"])
	}
	page, err := s.WatchHistory(ctx, "p1")
	if err != nil || page.Next != "p2" || got["watch_history"] != `{"cursor":"p1"}` {
		t.Fatalf("watch %+v %v %s", page, err, got["watch_history"])
	}
	if len(page.Plays) != 3 {
		t.Fatalf("kept %d plays: %+v", len(page.Plays), page.Plays)
	}
	if p := page.Plays[0]; p.Plays != 3 || p.Last == nil || len(p.IDs) != 1 || p.AccountName != "Ana" {
		t.Errorf("movie play %+v", p)
	}
	if p := page.Plays[1]; p.Plays != 1 || p.Season != 1 || p.Episode != 2 || p.Last == nil {
		t.Errorf("episode play %+v", p)
	}
	if p := page.Plays[2]; p.Plays != maxPlays || p.Last != nil {
		t.Errorf("odd play not clipped: %+v", p)
	}
}

func TestPluginServerHostileAnswers(t *testing.T) {
	many := func(item string, n int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(item+",", n), ",") + "]"
	}
	for _, c := range []struct {
		name, op, answer string
		run              func(*PluginServer) error
	}{
		{"not json", "libraries", `"nope"`, func(s *PluginServer) error { _, err := s.Libraries(context.Background()); return err }},
		{"too many libraries", "libraries", many(`{"key":"a","kind":"movie"}`, maxServerLibraries+1), func(s *PluginServer) error { _, err := s.Libraries(context.Background()); return err }},
		{"too many people", "people", many(`{"id":"a"}`, maxServerRows+1), func(s *PluginServer) error { _, err := s.People(context.Background()); return err }},
		{"too big a page", "watch_history", `{"plays":` + many(`{"account":"a","kind":"movie","ids":["tmdb:1"]}`, maxServerRows+1) + `}`, func(s *PluginServer) error { _, err := s.WatchHistory(context.Background(), ""); return err }},
		{"long cursor", "watch_history", `{"plays":[],"next":"` + strings.Repeat("x", 501) + `"}`, func(s *PluginServer) error { _, err := s.WatchHistory(context.Background(), ""); return err }},
		{"javascript link", "item_link", `{"url":"javascript:alert(1)"}`, func(s *PluginServer) error { _, err := s.ItemLink(context.Background(), "movie", nil); return err }},
		{"link with a user", "item_link", `{"url":"https://a:b@tofa.example/x"}`, func(s *PluginServer) error { _, err := s.ItemLink(context.Background(), "movie", nil); return err }},
		{"plugin error", "people", ``, func(s *PluginServer) error { _, err := s.People(context.Background()); return err }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ans := map[string]string{}
			if c.answer != "" {
				ans[c.op] = c.answer
			}
			if err := c.run(newServer(t, ans, nil)); err == nil {
				t.Fatal("taken")
			}
		})
	}
}

func TestPluginServerNotGranted(t *testing.T) {
	b := newTestBroker(map[string][]string{"msplug": {"media-servers.read"}})
	s := &PluginServer{Broker: b, Plugin: "msplug", Wait: time.Second}
	_, err := s.Health(context.Background())
	if !errors.Is(err, ErrNoProvider) || !errors.Is(err, mediaservers.ErrPluginDown) {
		t.Fatalf("err = %v", err)
	}
	if Scopes[MediaServer] != "media-servers.provider" {
		t.Fatal("scope")
	}
}
