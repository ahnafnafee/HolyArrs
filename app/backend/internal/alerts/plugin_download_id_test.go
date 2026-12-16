package alerts

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestPluginPayloadDownloadID(t *testing.T) {
	downloadID := int64(42)
	for _, tc := range []struct {
		name string
		data map[string]any
	}{
		{"with data", map[string]any{"release_id": 7, "save_path": "/data/downloads/Arrival"}},
		{"without data", nil},
		{"conflicting data", map[string]any{"download_id": 99}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := domain.Event{Kind: "download_sent", DownloadID: &downloadID, Data: tc.data}
			p := PluginPayload(Message{Moment: MomentGrab, Event: &e})
			b, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Data map[string]json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if string(got.Data["download_id"]) != "42" {
				t.Fatalf("plugin download_id = %s, want 42; payload: %s", got.Data["download_id"], b)
			}
			if tc.data != nil && tc.data["download_id"] != nil && tc.data["download_id"] != 99 {
				t.Fatalf("event data changed: %v", tc.data)
			}
		})
	}
}

func TestPluginPayloadWithoutDownloadID(t *testing.T) {
	for _, m := range []Message{
		{Moment: MomentTest},
		{Moment: MomentAdd, Event: &domain.Event{Kind: domain.EventTitleAdded}},
	} {
		if p := PluginPayload(m); p.Data["download_id"] != nil {
			t.Fatalf("download_id added without an associated download: %v", p.Data)
		}
	}
}

func TestPluginDownloadIDLiveAndReplay(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	tid := movieWorld(t, s)
	downloadID := int64(42)
	var mu sync.Mutex
	live := map[string]Payload{}
	record := func(name string, p Payload) {
		mu.Lock()
		defer mu.Unlock()
		live[name] = p
	}
	snd := &Sender{Store: s, Vault: v, Tap: func(m Message) {
		record(PluginEventOf(*m.Event), PluginPayload(m))
	}}
	snd.Watch(ctx)
	snd.WatchPlugins(ctx, func(name string, _ int64, p Payload) { record(name, p) })
	cases := []struct{ kind, name string }{
		{"download_sent", "download.grab"},
		{"download_finished", "download.done"},
		{"download_failed", "download.failed"},
		{"import_rejected", "download.rejected"},
		{"download_vanished", "download.vanished"},
	}
	var names []string
	for _, tc := range cases {
		names = append(names, tc.name)
		e := &domain.Event{Kind: tc.kind, TitleID: &tid, DownloadID: &downloadID, Summary: tc.kind,
			Data: map[string]any{"release_id": 7, "save_path": "/data/downloads/Arrival", "asked_by": "Ana"}}
		if err := s.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	snd.Wait()
	check := func(name string, p Payload) {
		t.Helper()
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Data struct {
				DownloadID int64           `json:"download_id"`
				ReleaseID  int64           `json:"release_id"`
				SavePath   string          `json:"save_path"`
				AskedBy    json.RawMessage `json:"asked_by"`
			} `json:"data"`
		}
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if got.Data.DownloadID != 42 || got.Data.ReleaseID != 7 || got.Data.SavePath != "Arrival" || len(got.Data.AskedBy) != 0 {
			t.Fatalf("%s: wrong download data or lost filtering: %s", name, b)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(live) != len(cases) {
		t.Fatalf("live events: %v", live)
	}
	for _, tc := range cases {
		check("live "+tc.name, live[tc.name])
	}
	replay := snd.PluginReplay(ctx, names, 0, 10)
	if len(replay) != len(cases) {
		t.Fatalf("replayed %d events, want %d", len(replay), len(cases))
	}
	for i, r := range replay {
		if r.Event != cases[i].name {
			t.Fatalf("replay event %q, want %q", r.Event, cases[i].name)
		}
		check("replay "+r.Event, r.Payload)
	}
}
