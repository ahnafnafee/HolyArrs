package sources

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Right after start a failing Source is tried again as soon as its short wait
// is over, with no feed check in between, and its recovery is told on.
func TestRetryStartup(t *testing.T) {
	keep := startedAt
	t.Cleanup(func() { startedAt = keep })
	ctx := context.Background()
	var up atomic.Bool
	var calls atomic.Int32
	f := seed(t, capsServer(t, &up, &calls))
	told := 0
	s := &Searcher{Store: f.s, OnRecovered: func(context.Context) { told++ }}
	waitOver := func() {
		exec(t, f, `UPDATE sources SET paused_until = ? WHERE state = 'paused'`, database.FormatTime(time.Now().Add(-time.Second)))
	}
	read := func() domain.Source {
		var src domain.Source
		if err := database.Get(ctx, f.s.Read(), "sources", f.srcID, &src); err != nil {
			t.Fatal(err)
		}
		return src
	}
	run := func() {
		if err := s.RetryStartup(ctx); err != nil {
			t.Fatal(err)
		}
	}
	events := func() int {
		es, _, err := f.s.Events(ctx, database.EventFilter{Kinds: []string{"source_paused"}})
		if err != nil {
			t.Fatal(err)
		}
		return len(es)
	}
	exec(t, f, `UPDATE sources SET state = 'paused', pause_reason = 'down', paused_until = ?, extra = json_set(extra, '$.failures', '1')`,
		database.FormatTime(time.Now().Add(time.Minute)))

	startedAt = time.Now()
	run()
	if calls.Load() != 0 {
		t.Fatal("a Source still waiting was called")
	}
	exec(t, f, `UPDATE sources SET pause_reason = 'login_refused'`)
	waitOver()
	run()
	if calls.Load() != 0 {
		t.Fatal("a refused sign-in was tried again")
	}
	exec(t, f, `UPDATE sources SET pause_reason = 'down'`)
	waitOver()
	run()
	if src := read(); calls.Load() == 0 || src.State != "paused" || !src.PausedUntil.After(time.Now()) {
		t.Fatalf("still down: calls %d state %q", calls.Load(), src.State)
	}
	if events() != 0 {
		t.Fatal("a quiet retry wrote a pause to History")
	}

	up.Store(true)
	waitOver()
	startedAt = time.Now().Add(-time.Hour)
	n := calls.Load()
	run()
	if calls.Load() != n {
		t.Fatal("retried long after start")
	}

	startedAt = time.Now()
	run()
	if src := read(); src.State != "enabled" || HealthOf(src).State != StateWorking || told != 1 {
		t.Fatalf("state %q told %d", src.State, told)
	}
	n = calls.Load()
	run()
	if calls.Load() != n {
		t.Fatal("a working Source was called")
	}
}
