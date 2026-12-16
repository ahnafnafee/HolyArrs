package health

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func explainDetails(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN %q: %v", query, err)
	}
	defer rows.Close()
	var details []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return details
}

// Every read of a kind's newest finished Job goes through jobs_finished, so
// its cost does not grow with the Job history.
func TestSchedulesBatchQueryPlans(t *testing.T) {
	t.Parallel()
	f := newCtl(t)
	db := f.s.Read()

	for _, tc := range []struct {
		name  string
		sql   string
		index string
	}{
		{"liveCounts", scheduleLiveCountsSQL, "jobs_next"},
		{"latestFinished", "SELECT * FROM jobs WHERE " + strings.ReplaceAll(scheduleLatestFinishedWhere, "?", "''"), "jobs_finished"},
	} {
		joined := strings.Join(explainDetails(t, db, tc.sql), " | ")
		if !strings.Contains(joined, tc.index) {
			t.Errorf("%s: expected the %s index in the plan, got: %s", tc.name, tc.index, joined)
		}
		if strings.Contains(joined, "SCAN jobs") || strings.Contains(joined, "SCAN j ") || strings.Contains(joined, "TEMP B-TREE FOR ORDER BY") {
			t.Errorf("%s: the plan reads the whole Job history: %s", tc.name, joined)
		}
	}
}

// A damaged Job never breaks what does not show it: the list for a kind
// without a schedule, and saving one schedule for any other kind.
func TestDamagedJobStaysWithItsKind(t *testing.T) {
	t.Parallel()
	f := newCtl(t)
	damaged := func(kind string) {
		t.Helper()
		if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, state, run_after, result, asked_by)
				VALUES ('2026-01-01T00:00:00Z', '{"kind":"system"}', '2026-01-01T00:00:00Z', '{"kind":"system"}', ?, 'done', '2026-01-01T00:00:00Z', '{broken', '{"kind":"system"}')`, kind)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	damaged("not_scheduled")
	do(t, "GET", f.srv.URL+"/api/v1/schedules", "", 200)
	damaged("rescan_library")
	do(t, "PUT", f.srv.URL+"/api/v1/schedules/feed_check", `{"every_s":900}`, 200)
}

func TestListSchedulesReadsEveryKind(t *testing.T) {
	t.Parallel()
	f := newCtl(t)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Second)
	earlier := now.Add(-10 * time.Minute)
	laterStart := now.Add(-2 * time.Minute)
	laterEnd := now.Add(-90 * time.Second)

	// Queued Jobs wait an hour, so the fixture's own workers never take one.
	runAfter := now.Add(time.Hour)
	err := f.s.Write(ctx, func(tx *sql.Tx) error {
		rows := []struct {
			kind    string
			state   string
			started *time.Time
			ended   *time.Time
			result  string
			errJSON *string
		}{
			// Older done job + newer failed job for feed_check (latest should win)
			{"feed_check", "done", &earlier, &earlier, `{"skipped":"older"}`, nil},
			{"feed_check", "failed", &laterStart, &laterEnd, `{}`, ptr(`{"message":"boom"}`)},
			// Both queued and running jobs for health_check (running should win)
			{"health_check", "queued", nil, nil, `{}`, nil},
			{"health_check", "running", &laterStart, nil, `{}`, nil},
			// Queued only + cancelled finished with skipped note for search_missing
			{"search_missing", "cancelled", &laterStart, &laterEnd, `{"skipped":"all caught up"}`, nil},
			{"search_missing", "queued", nil, nil, `{}`, nil},
		}
		for _, r := range rows {
			var sAt, eAt any
			if r.started != nil {
				sAt = database.FormatTime(*r.started)
			}
			if r.ended != nil {
				eAt = database.FormatTime(*r.ended)
			}
			var errCol any
			if r.errJSON != nil {
				errCol = *r.errJSON
			}
			if _, err := tx.Exec(
				`INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, params, priority, state, attempt, max_attempts, run_after, started_at, ended_at, result, error, asked_by)
				 VALUES (?, '{"kind":"system"}', ?, '{"kind":"system"}', ?, '{}', 'normal', ?, 1, 3, ?, ?, ?, ?, ?, '{"kind":"system"}')`,
				database.FormatTime(now), database.FormatTime(now), r.kind, r.state, database.FormatTime(runAfter), sAt, eAt, r.result, errCol,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var got schedulesAnswer
	if err := json.Unmarshal(do(t, "GET", f.srv.URL+"/api/v1/schedules", "", 200), &got); err != nil {
		t.Fatal(err)
	}

	// Verify specific batched behaviors.
	feed := scheduleNamed(t, got, "feed_check")
	if feed.LastJob != "failed" || feed.LastJobError != "boom" || feed.LastJobSeconds == nil || *feed.LastJobSeconds != 30 {
		t.Fatalf("feed_check unexpected: %+v", feed)
	}
	health := scheduleNamed(t, got, "health_check")
	if health.State != "running" {
		t.Fatalf("health_check expected running, got %+v", health)
	}
	missing := scheduleNamed(t, got, "search_missing")
	if missing.State != "queued" || missing.LastJob != "cancelled" || missing.LastJobNote != "all caught up" {
		t.Fatalf("search_missing unexpected: %+v", missing)
	}

	if health.LastJob != "" || missing.LastJobEnded == nil || !missing.LastJobEnded.Equal(laterEnd) {
		t.Fatalf("last finished Job wrong: health_check %+v, search_missing %+v", health, missing)
	}
	// A kind that never ran is listed, waiting, with no last Job.
	never := scheduleNamed(t, got, "rescan_library")
	if never.State != "waiting" || never.LastJob != "" || never.LastJobEnded != nil || never.LastJobSeconds != nil {
		t.Fatalf("rescan_library unexpected: %+v", never)
	}

	// Changing one schedule answers the same row as the list.
	var one ScheduleView
	if err := json.Unmarshal(do(t, "PUT", f.srv.URL+"/api/v1/schedules/search_missing", `{"every_s":`+strconv.FormatInt(missing.EverySeconds, 10)+`}`, 200), &one); err != nil {
		t.Fatal(err)
	}
	// Saving an interval works the next run out again; the rest is the same.
	one.NextRun, missing.NextRun = nil, nil
	if !reflect.DeepEqual(one, missing) {
		t.Fatalf("one schedule %+v, in the list %+v", one, missing)
	}
}

func ptr(s string) *string { return &s }
