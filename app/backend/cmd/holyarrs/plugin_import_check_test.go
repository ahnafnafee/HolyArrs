package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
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
			got := checkAll(context.Background(), b, c.holders, func(id string) hooks.ImportCheckJob { return hooks.ImportCheckJob{DownloadID: 1, Kind: "movie"} }, &tr, checkExtra{})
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
	got := checkAll(ctx, b, []string{"slow"}, func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{} }, &tr, checkExtra{})
	if got.Answer != importer.CheckPass || len(tr.Now()) != 1 {
		t.Fatalf("stopping: %+v, trouble %v", got, tr.Now())
	}
	got = checkAll(context.Background(), hooks.NewBroker(), nil, func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{} }, &tr, checkExtra{})
	if got.Answer != importer.CheckPass || len(tr.Now()) != 0 {
		t.Fatalf("after: %+v, trouble %v", got, tr.Now())
	}
}

// The check is always wired, but a plugin looks only once one checks imports:
// with none, a pack's finished episodes need not wait for the whole torrent.
func TestImportCheckOnOnlyWithAPlugin(t *testing.T) {
	b := hooks.NewBroker()
	b.Granted = func(string) []string { return []string{"sources.import-check"} }
	b.Covers = func(held []string, need string) bool { return slices.Contains(held, need) }
	im := &importer.Importer{}
	wireImportCheck(im, b, func() *plugins.Engine { return nil }, &health.Engine{})
	if im.Check == nil || im.CheckOn == nil || im.CheckOn() {
		t.Fatalf("no plugin: check set %v, on %v", im.Check != nil, im.CheckOn != nil && im.CheckOn())
	}
	fakeChecker(t, b, "a", "pass", 0)
	if !im.CheckOn() {
		t.Fatal("a running checker does not count")
	}
}

// wait and replace rank between review and pass, a replacement folder is only
// used once it is checked, and a plugin that answered wait is still waited for
// when it is restarting.
func TestCheckAllWaitAndReplace(t *testing.T) {
	const reply = `{"answer":"replace","folder":"out","path":"dl-1"}`
	ok := func(string, string, string) (string, error) { return "/plugin/out/dl-1", nil }
	bad := func(string, string, string) (string, error) { return "", errors.New("not its folder") }
	for _, c := range []struct {
		name    string
		reply   string
		resolve func(string, string, string) (string, error)
		waiting []string
		live    bool
		gone    bool
		want    string
		dir     string
	}{
		{"wait", `{"answer":"wait"}`, ok, nil, true, false, importer.CheckWait, ""},
		{"replace", reply, ok, nil, true, false, importer.CheckReplace, "/plugin/out/dl-1"},
		{"replace outside its folders", reply, bad, nil, true, false, importer.CheckPass, ""},
		{"replace naming no folder", `{"answer":"replace"}`, ok, nil, true, false, importer.CheckPass, ""},
		{"restarting while waited for", "", ok, []string{"enc"}, false, false, importer.CheckWait, ""},
		{"turned off while waited for", "", ok, []string{"enc"}, false, true, importer.CheckPass, ""},
		{"not running and never asked", "", ok, nil, false, false, importer.CheckPass, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := hooks.NewBroker()
			b.Granted = func(string) []string { return []string{"sources.import-check"} }
			b.Covers = func(held []string, need string) bool { return slices.Contains(held, need) }
			if c.live {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				go func() {
					for ctx.Err() == nil {
						j, got, err := b.Next(ctx, "enc", hooks.ImportCheck, 50*time.Millisecond)
						if err != nil {
							return
						}
						if got {
							_ = b.Answer("enc", hooks.ImportCheck, j.ID, hooks.Answer{Data: json.RawMessage(c.reply)})
						}
					}
				}()
				for !slices.Contains(b.Providers(hooks.ImportCheck), "enc") {
					time.Sleep(5 * time.Millisecond)
				}
			}
			var tr importCheckTrouble
			holders := c.waiting // a waited-for plugin that also holds is not sent to Review
			if c.gone {
				holders = nil // one that is turned off holds nothing either
			}
			got := checkAll(context.Background(), b, holders,
				func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{DownloadID: 1} }, &tr,
				checkExtra{waiting: c.waiting, replaceDir: c.resolve, gone: func(string) bool { return c.gone }})
			if got.Answer != c.want || got.Dir != c.dir {
				t.Fatalf("got %+v", got)
			}
			if c.want == importer.CheckWait && !slices.Equal(got.Waiting, []string{"enc"}) {
				t.Fatalf("waiting %v", got.Waiting)
			}
		})
	}
}

// A wait from a plugin that must check is marked, so it is not skipped later.
func TestCheckAllMarksARequiredWait(t *testing.T) {
	for _, holders := range [][]string{{"enc"}, nil} {
		var tr importCheckTrouble
		got := checkAll(context.Background(), hooks.NewBroker(), holders, func(string) hooks.ImportCheckJob { return hooks.ImportCheckJob{} }, &tr, checkExtra{waiting: []string{"enc"}})
		if got.Answer != importer.CheckWait || got.Hold != (holders != nil) {
			t.Fatalf("holders %v: %+v", holders, got)
		}
	}
}
