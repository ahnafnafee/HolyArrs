package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
)

func newListPlugin(t *testing.T, answers map[string]string, got map[string]string) *PluginLists {
	b := newTestBroker(map[string][]string{"mdblist": {"requests.list-source"}, "quiet": {"requests.list-source"}})
	stub(t, b, "mdblist", Lists, func(j Job) Answer {
		if got != nil {
			got[j.Op] = string(j.Payload)
		}
		a, ok := answers[j.Op]
		if !ok {
			return Answer{Error: "not supported"}
		}
		return Answer{Data: json.RawMessage(a)}
	})
	return &PluginLists{Broker: b, Wait: time.Second, Name: func(id string) string {
		if id == "mdblist" {
			return "MDBList"
		}
		return ""
	}}
}

func TestPluginListsOps(t *testing.T) {
	got := map[string]string{}
	p := newListPlugin(t, map[string]string{
		"lists": `[{"ref":"ana/top","name":"Ana's top\nlist","title_kind":"movie"},{"ref":"","name":"none"},{"ref":"x","title_kind":"album"},{"ref":"shows","name":"Shows","title_kind":"show"}]`,
		"entries": `{"entries":[{"tmdb":"603","imdb":"tt0133093","name":"The Matrix"},{"tvdb":"81189","name":"Breaking Bad"},
			{"tmdb":"not a number","name":"Odd"},{"name":"No ids"}],"unchanged":false}`,
	}, got)
	ctx := context.Background()

	ls, err := p.Lists(ctx)
	if err != nil || len(ls) != 2 {
		t.Fatalf("lists %+v %v", ls, err)
	}
	if ls[0] != (requests.PluginList{Plugin: "mdblist", PluginName: "MDBList", Ref: "ana/top", Name: "Ana's top list", TitleKind: "movie"}) {
		t.Fatalf("first list %+v", ls[0])
	}
	es, unchanged, err := p.Entries(ctx, "mdblist", "ana/top", "movie", "")
	// A bad id is dropped but the entry stays, so the read counts it as skipped.
	if err != nil || unchanged || len(es) != 4 || es[0].TMDB != "603" || es[0].IMDB != "tt0133093" || es[1].TVDB != "81189" || es[2] != (requests.PluginListEntry{Name: "Odd"}) {
		t.Fatalf("entries %+v %v %v", es, unchanged, err)
	}
	if want := `{"ref":"ana/top","title_kind":"movie"}`; got["entries"] != want {
		t.Fatalf("entries payload %s", got["entries"])
	}
}

func TestPluginListsUnchangedAndLimits(t *testing.T) {
	p := newListPlugin(t, map[string]string{"entries": `{"entries":[{"tmdb":"603"}],"unchanged":true}`}, nil)
	if es, unchanged, err := p.Entries(context.Background(), "mdblist", "ana/top", "movie", ""); err != nil || !unchanged || es != nil {
		t.Fatalf("unchanged %+v %v %v", es, unchanged, err)
	}

	var b strings.Builder
	b.WriteString(`{"entries":[`)
	for i := range maxListEntries + 1 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"tmdb":"%d"}`, i+1)
	}
	b.WriteString(`]}`)
	p = newListPlugin(t, map[string]string{"entries": b.String()}, nil)
	if _, _, err := p.Entries(context.Background(), "mdblist", "big", "movie", ""); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("a list over the limit was taken: %v", err)
	}
}

// A plugin that is not polling is reported as not running, and Lists skips
// it rather than failing the whole picker.
func TestPluginListsStoppedPlugin(t *testing.T) {
	p := newListPlugin(t, map[string]string{"lists": `[{"ref":"a","name":"A","title_kind":"movie"}]`}, nil)
	if _, _, err := p.Entries(context.Background(), "quiet", "a", "movie", ""); !errors.Is(err, requests.ErrPluginNotRunning) {
		t.Fatalf("stopped plugin: %v", err)
	}
	ls, err := p.Lists(context.Background())
	if err != nil || len(ls) != 1 || ls[0].Plugin != "mdblist" {
		t.Fatalf("lists with a quiet plugin %+v %v", ls, err)
	}
	if Scopes[Lists] != "requests.list-source" {
		t.Fatalf("scope %q", Scopes[Lists])
	}
}
