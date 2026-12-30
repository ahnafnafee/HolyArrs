package health

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestSettingsStatusSourceWarnings(t *testing.T) {
	t.Parallel()
	a := SettingsStatus(StatusInput{Sources: []NamedState{{"Down", "unreachable"}, {"Slow", "rate_limited"}, {"Lan", "blocked"}, {"Guarded", "bot_check"}, {"Banned", "site_ban"}, {"Off", "disabled"}, {"Ok", "working"}},
		SourcesNear: []string{"The Source Ok is close to its search limit (8 of 10)"}, Now: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)})
	want := []StatusItem{
		{"copies", "/settings/sources", "The Source Down is not answering", "error"},
		{"copies", "/settings/sources", "The Source Slow asked HolyArrs to slow down, so it waits a while", "warning"},
		{"copies", "/settings/sources", "The Source Lan is blocked from the local network", "warning"},
		{"copies", "/settings/sources", "The Source Guarded is behind a bot check HolyArrs cannot pass", "warning"},
		{"copies", "/settings/sources", "The site behind the Source Banned refuses HolyArrs's address", "warning"},
		{"copies", "/settings/sources", "The Source Ok is close to its search limit (8 of 10)", "warning"},
	}
	if !slices.Equal(a.Items, want) {
		t.Fatalf("got  %+v\nwant %+v", a.Items, want)
	}
}

// Titles no Source would search for because of tags get one warning on the Sources page.
func TestSettingsStatusStrandedTitles(t *testing.T) {
	t.Parallel()
	line := "2 titles have no Source that searches for them: every Source they could use has a tag they do not share, or their Pick rules leave the Source out"
	a := SettingsStatus(StatusInput{Sources: []NamedState{{"Toloka", "working"}}, SourcesStranded: line, Now: time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)})
	want := []StatusItem{{"copies", "/settings/sources", line, "warning"}}
	if !slices.Equal(a.Items, want) {
		t.Fatalf("got  %+v\nwant %+v", a.Items, want)
	}
	// With the Sources part off there are no Sources to read, and nothing is said.
	if a := SettingsStatus(StatusInput{SourcesStranded: line, Now: time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)}); slices.ContainsFunc(a.Items, func(i StatusItem) bool { return i.Text == line }) {
		t.Fatalf("said with no Sources: %+v", a.Items)
	}
}

// #2046: a Downloader that stalled and moved no byte since is a warning, not Working.
func TestSettingsStatusStalledDownloader(t *testing.T) {
	t.Parallel()
	a := SettingsStatus(StatusInput{Downloaders: []NamedState{{"Vpn", "stalled"}, {"Ok", "working"}}, Now: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)})
	want := []StatusItem{{"copies", "/settings/downloaders", "The Downloader Vpn stalled and has not moved since", "warning"}}
	if !slices.Equal(a.Items, want) {
		t.Fatalf("got  %+v\nwant %+v", a.Items, want)
	}
}

func TestSettingsStatusSourceRecovery(t *testing.T) {
	w := newWorld(t)
	w.exec(t, `INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url, use_for, kinds, categories, limits, priority, state, pause_reason, extra)
		VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'Lab', 'torrent', 'torznab', 'http://x/api', '{}', '[]', '{}', '{}', 25, 'paused', 'down', '{}')`)
	if c := w.run(t)["source:1"]; c.State != Warning {
		t.Fatalf("expected saved failure, got %+v", c)
	}
	st := &StatusHandlers{Store: w.s, Engine: w.e}
	status := func() []StatusItem {
		t.Helper()
		in, err := st.statusInput(t.Context(), w.now)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(SettingsStatus(in).Items, func(i StatusItem) bool { return i.Page != "/settings/sources" })
	}
	if got := status(); len(got) != 1 || got[0].Text != "The Source Lab is not answering" {
		t.Fatalf("active failure: %+v", got)
	}
	// The live read can precede the asynchronous update to the saved check.
	w.exec(t, "UPDATE sources SET state = 'enabled', pause_reason = NULL")
	if got := status(); len(got) != 2 || !strings.Contains(got[0].Text, "RSS monitoring") || !strings.Contains(got[1].Text, "Automatic searches") {
		t.Fatalf("expected just the two configuration warnings: %+v", got)
	}
	w.e.Status.answer = &StatusAnswer{}
	w.e.Recovered(t.Context(), "source")
	w.e.Wait()
	checks, err := List(t.Context(), w.s)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(checks, func(c domain.HealthCheck) bool { return c.Key == "source:1" && c.State == OK }) {
		t.Fatalf("recovery left the saved check unhealthy: %+v", checks)
	}
	if w.e.Status.answer != nil {
		t.Fatal("recovery kept the old Settings answer")
	}
	w.run(t)
	w.exec(t, `UPDATE sources SET use_for = '{"feed":true,"auto_search":true}'`)
	if got := status(); len(got) != 0 {
		t.Fatalf("restored coverage: %+v", got)
	}
}

// #2234: both all-Indexers warnings share the subject Indexers and must both be listed.
func TestSettingsStatusBothIndexerChecks(t *testing.T) {
	t.Parallel()
	feed, auto := check("source", "Indexers", "warning", "feed line"), check("source", "Indexers", "warning", "auto line")
	feed.Key, auto.Key = "sources:feed", "sources:auto"
	a := SettingsStatus(StatusInput{Checks: []domain.HealthCheck{feed, auto}, Now: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)})
	n := 0
	for _, i := range a.Items {
		if i.Text == "Indexers: feed line" || i.Text == "Indexers: auto line" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want both Indexer warnings, got %+v", a.Items)
	}
}

// The status reads stalled Downloaders through the Manager when it has one, so
// a Downloader that moves data now is not called stalled.
func TestSettingsStatusAsksTheManagerForStalls(t *testing.T) {
	w := newWorld(t)
	w.addDownloader(t, "Vpn", "ok")
	w.exec(t, "UPDATE downloaders SET last_error = ''")
	states := func(stalled map[int64]time.Time) []NamedState {
		t.Helper()
		asked := false
		st := &StatusHandlers{Store: w.s, Engine: w.e, StalledDownloaders: func(context.Context, time.Time) (map[int64]time.Time, map[int64]string, error) {
			asked = true
			return stalled, nil, nil
		}}
		in, err := st.statusInput(t.Context(), w.now)
		if err != nil {
			t.Fatal(err)
		}
		if !asked {
			t.Fatal("the Manager was not asked")
		}
		return in.Downloaders
	}
	if got := states(map[int64]time.Time{1: w.now.Add(time.Hour)}); len(got) != 1 || got[0].State != "stalled" {
		t.Fatalf("stalled by the Manager: %+v", got)
	}
	if got := states(nil); len(got) != 1 || got[0].State == "stalled" {
		t.Fatalf("moving by the Manager: %+v", got)
	}
}

// With the Sources part off, statusInput skips NearCap, Stranded, and source
// coverage checks altogether. Renaming titles proves Stranded never runs, and
// a configured source row stays out of Sources and SourcesNear.
func TestSettingsStatusSkipsSourcesWhenOff(t *testing.T) {
	w := newWorld(t)
	w.e.SourcesOn = func() bool { return false }
	w.exec(t, `INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url, use_for, kinds, categories, limits, priority, state, pause_reason, extra)
		VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'Lab', 'torrent', 'torznab', 'http://x/api', '{}', '[]', '{}', '{}', 25, 'enabled', NULL, '{}')`)
	w.exec(t, `INSERT INTO health_checks (check_key, kind, subject, state, message, since, checked_at)
		VALUES ('source:1', 'source', 'Lab', 'warning', 'down', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')`)
	w.exec(t, `PRAGMA foreign_keys = OFF`)
	w.exec(t, `ALTER TABLE titles RENAME TO titles_hidden`)
	defer w.exec(t, `ALTER TABLE titles_hidden RENAME TO titles`)

	st := &StatusHandlers{Store: w.s, Engine: w.e}
	in, err := st.statusInput(t.Context(), w.now)
	if err != nil {
		t.Fatalf("statusInput with Sources off: %v", err)
	}
	if len(in.Sources) != 0 || len(in.SourcesNear) != 0 || in.SourcesStranded != "" {
		t.Fatalf("unexpected source fields when off: %+v %+v %q", in.Sources, in.SourcesNear, in.SourcesStranded)
	}
	if slices.ContainsFunc(in.Checks, func(c domain.HealthCheck) bool { return c.Kind == "source" }) {
		t.Fatalf("source check left in Checks: %+v", in.Checks)
	}
}
