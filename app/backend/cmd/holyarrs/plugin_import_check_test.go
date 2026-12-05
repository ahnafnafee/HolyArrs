package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
)

func TestImportCheckStrictestWins(t *testing.T) {
	for _, c := range []struct {
		a, b string
		more bool
	}{
		{importer.CheckReject, importer.CheckReview, true},
		{importer.CheckReview, importer.CheckPass, true},
		{importer.CheckPass, importer.CheckPass, false},
		{importer.CheckPass, importer.CheckReject, false},
	} {
		if (strictness(c.a) > strictness(c.b)) != c.more {
			t.Errorf("%s vs %s", c.a, c.b)
		}
	}
}

func TestImportCheckTrouble(t *testing.T) {
	var tr importCheckTrouble
	tr.set("fp", "the plugin did not answer in time")
	if tr.Now()["fp"] == "" {
		t.Fatal("not recorded")
	}
	tr.clear("fp")
	if len(tr.Now()) != 0 {
		t.Fatal("not cleared")
	}
}

// fakeChecker polls the import-check hook like a plugin and answers each job
// with answer, or with an error when answer is "".
func fakeChecker(t *testing.T, b *hooks.Broker, id, answer string, delay time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		for ctx.Err() == nil {
			j, ok, err := b.Next(ctx, id, hooks.ImportCheck, 50*time.Millisecond)
			if err != nil {
				return
			}
			if !ok {
				continue
			}
			go func() {
				time.Sleep(delay)
				a := hooks.Answer{Error: "fingerprint server down"}
				if answer != "" {
					a = hooks.Answer{Data: json.RawMessage(`{"answer":"` + answer + `","reason":"why ` + id + `"}`)}
				}
				_ = b.Answer(id, hooks.ImportCheck, j.ID, a)
			}()
		}
	}()
	for !slices.Contains(b.Providers(hooks.ImportCheck), id) {
		time.Sleep(5 * time.Millisecond)
	}
}

// Every live checker is asked at once and the strictest answer wins; a
// checker that fails lets the download in unless its owner chose to hold,
// and a holder that is not running holds it too. Health hears of each
// failure and forgets it on the next good answer.
func TestCheckAllWithPlugins(t *testing.T) {
	for _, c := range []struct {
		name     string
		answers  map[string]string // plugin -> answer ("" = error)
		holders  []string
		want     string
		reason   string
		troubled []string
	}{
		{"none", nil, nil, importer.CheckPass, "", nil},
		{"one pass", map[string]string{"a": "pass"}, nil, importer.CheckPass, "", nil},
		{"review beats pass", map[string]string{"a": "pass", "b": "review"}, nil, importer.CheckReview, "b: why b", nil},
		{"reject beats review", map[string]string{"a": "reject", "b": "review"}, nil, importer.CheckReject, "a: why a", nil},
		{"error lets it in", map[string]string{"a": ""}, nil, importer.CheckPass, "", []string{"a"}},
		{"error holds when chosen", map[string]string{"a": ""}, []string{"a"}, importer.CheckReview, "a: could not check it: fingerprint server down", []string{"a"}},
		{"stopped holder holds", nil, []string{"gone"}, importer.CheckReview, "gone: could not check it: " + hooks.ErrNoProvider.Error(), []string{"gone"}},
		{"reject still beats a hold", map[string]string{"a": "", "b": "reject"}, []string{"a"}, importer.CheckReject, "b: why b", []string{"a"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			grants := map[string][]string{}
			for id := range c.answers {
				grants[id] = []string{"sources.import-check"}
			}
			b := hooks.NewBroker()
			b.Granted = func(p string) []string { return grants[p] }
			b.Covers = func(held []string, need string) bool { return slices.Contains(held, need) }
			for id, a := range c.answers {
				fakeChecker(t, b, id, a, 150*time.Millisecond)
			}
			var tr importCheckTrouble
			tr.set("a", "old trouble") // a good answer clears it
			start := time.Now()
			got := checkAll(context.Background(), b, c.holders, func(id string) hooks.ImportCheckJob { return hooks.ImportCheckJob{DownloadID: 1, Kind: "movie"} }, &tr)
			if took := time.Since(start); len(c.answers) > 1 && took > 280*time.Millisecond {
				t.Errorf("plugins were asked one after another (%v)", took)
			}
			if got.Answer != c.want || got.Reason != c.reason {
				t.Fatalf("got %+v, want %s %q", got, c.want, c.reason)
			}
			var troubled []string
			for id, why := range tr.Now() {
				if why != "old trouble" {
					troubled = append(troubled, id)
				}
			}
			slices.Sort(troubled)
			if !slices.Equal(troubled, c.troubled) {
				t.Fatalf("health trouble %v, want %v", troubled, c.troubled)
			}
		})
	}
}

// A stop while plugins look is no plugin's fault: nothing is held and Health
// hears nothing. A plugin that no longer checks imports drops out of Health.
func TestCheckAllStopAndForget(t *testing.T) {
	b := hooks.NewBroker()
	b.Granted = func(string) []string { return []string{"sources.import-check"} }
	b.Covers = func(held []string, need string) bool { return slices.Contains(held, need) }
	fakeChecker(t, b, "slow", "reject", time.Hour)
	var tr importCheckTrouble
	tr.set("removed", "the plugin was stopped")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	got := checkAll(ctx, b, []string{"slow"}, func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{} }, &tr)
	if got.Answer != importer.CheckPass || len(tr.Now()) != 1 {
		t.Fatalf("stopping: %+v, trouble %v", got, tr.Now())
	}
	got = checkAll(context.Background(), hooks.NewBroker(), nil, func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{} }, &tr)
	if got.Answer != importer.CheckPass || len(tr.Now()) != 0 {
		t.Fatalf("after: %+v, trouble %v", got, tr.Now())
	}
}
