package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

type subjectHoldGate struct {
	allowID int64
}

func (g subjectHoldGate) Active() bool { return true }
func (g subjectHoldGate) Held(_ context.Context, _ database.Querier, _ string, subj *database.Subject) bool {
	return subj == nil || subj.ID != g.allowID
}
func (g subjectHoldGate) KindOff(string) bool { return false }

func explainPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN failed for %q: %v", query, err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestClaimQueryPlans(t *testing.T) {
	s := newStore(t, t.TempDir())
	defer s.Close()
	db := s.Read()
	now := database.FormatTime(time.Now().UTC())
	past := database.FormatTime(time.Now().UTC().Add(-time.Minute))

	cases := []struct {
		name  string
		query string
		args  []any
	}{
		{
			name:  "claimReady_all",
			query: claimReadySQL(""),
			args:  []any{now},
		},
		{
			name:  "claimReady_pool",
			query: claimReadySQL(" AND kind IN (?, ?)"),
			args:  []any{now, "search_slot", "refresh_title"},
		},
		{
			name:  "claimNext_all",
			query: claimNextSQL(""),
			args:  []any{"normal", now},
		},
		{
			name:  "claimNext_pool",
			query: claimNextSQL(" AND kind IN (?, ?)"),
			args:  []any{"normal", now, "search_slot", "refresh_title"},
		},
		{
			name:  "gatedPage_first_all",
			query: gatedPageSQL("", false),
			args:  []any{"normal", now, claimPage},
		},
		{
			name:  "gatedPage_first_pool",
			query: gatedPageSQL(" AND kind NOT IN (?)", false),
			args:  []any{"normal", now, "search_slot", claimPage},
		},
		{
			name:  "gatedPage_cursor_all",
			query: gatedPageSQL("", true),
			args:  []any{"normal", past, now, past, int64(200), claimPage},
		},
		{
			name:  "gatedPage_cursor_pool",
			query: gatedPageSQL(" AND kind NOT IN (?)", true),
			args:  []any{"normal", past, now, past, int64(200), "search_slot", claimPage},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := explainPlan(t, db, tc.query, tc.args...)
			if !strings.Contains(plan, "jobs_next") {
				t.Fatalf("expected jobs_next index in plan, got:\n%s", plan)
			}
			if strings.Contains(plan, "TEMP B-TREE") {
				t.Fatalf("unexpected TEMP B-TREE in plan:\n%s", plan)
			}
			if strings.Contains(plan, "SCAN jobs") {
				t.Fatalf("unexpected table scan in plan:\n%s", plan)
			}
		})
	}
}

func TestClaimPriorityAndKeysetPagination(t *testing.T) {
	ctx := context.Background()

	t.Run("ungated priority and run_after order", func(t *testing.T) {
		s := newStore(t, t.TempDir())
		defer s.Close()
		q := New(s, Options{Workers: 1})

		now := time.Now().UTC()
		sameTS := now.Add(-10 * time.Minute)
		earlierTS := now.Add(-20 * time.Minute)
		futureTS := now.Add(time.Hour)

		insert := func(prio string, runAfter time.Time, subjID int64) int64 {
			t.Helper()
			var id int64
			err := s.Write(ctx, func(tx *sql.Tx) error {
				res, err := tx.Exec(`INSERT INTO jobs(
					created_at, created_by, updated_at, updated_by,
					kind, subject, params, priority, state, run_after, asked_by
				) VALUES (?, '{"kind":"system"}', ?, '{"kind":"system"}', 'search_slot', ?, '{}', ?, 'queued', ?, '{"kind":"system"}')`,
					database.FormatTime(now), database.FormatTime(now),
					fmt.Sprintf(`{"type":"slot","id":%d}`, subjID), prio, database.FormatTime(runAfter))
				if err != nil {
					return err
				}
				id, err = res.LastInsertId()
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return id
		}

		idIdle := insert("idle", earlierTS, 1)
		idNormalSecond := insert("normal", sameTS, 2)
		idNormalThird := insert("normal", sameTS, 3)
		idNormalFirst := insert("normal", earlierTS, 4)
		idNow := insert("now", sameTS, 5)
		_ = insert("now", futureTS, 6) // not due yet

		wantOrder := []int64{idNow, idNormalFirst, idNormalSecond, idNormalThird, idIdle}
		for i, want := range wantOrder {
			j, ok, err := q.claim(ctx, "")
			if err != nil || !ok {
				t.Fatalf("claim %d: ok=%v err=%v", i, ok, err)
			}
			if j.ID != want {
				t.Fatalf("claim %d: got job %d (prio=%s), want %d", i, j.ID, j.Priority, want)
			}
		}
		if j, ok, err := q.claim(ctx, ""); err != nil || ok {
			t.Fatalf("expected no more due jobs, got id=%d ok=%v err=%v", j.ID, ok, err)
		}
	})

	t.Run("gated keyset crosses page boundary with identical run_after", func(t *testing.T) {
		s := newStore(t, t.TempDir())
		defer s.Close()
		q := New(s, Options{Workers: 1})

		now := time.Now().UTC()
		sameTS := database.FormatTime(now.Add(-5 * time.Minute))
		nowStr := database.FormatTime(now)

		// Insert 250 held normal jobs with the exact same run_after, then 1
		// claimable normal job at that same timestamp, plus a claimable idle job.
		const heldCount = claimPage + 50
		var wantNormalID, wantIdleID int64
		err := s.Write(ctx, func(tx *sql.Tx) error {
			stmt, err := tx.Prepare(`INSERT INTO jobs(
				created_at, created_by, updated_at, updated_by,
				kind, subject, params, priority, state, run_after, asked_by
			) VALUES (?, '{"kind":"system"}', ?, '{"kind":"system"}', 'search_slot', ?, '{}', ?, 'queued', ?, '{"kind":"system"}')`)
			if err != nil {
				return err
			}
			defer stmt.Close()
			for i := 1; i <= heldCount; i++ {
				if _, err := stmt.Exec(nowStr, nowStr, fmt.Sprintf(`{"type":"slot","id":%d}`, i), "normal", sameTS); err != nil {
					return err
				}
			}
			res, err := stmt.Exec(nowStr, nowStr, `{"type":"slot","id":9001}`, "normal", sameTS)
			if err != nil {
				return err
			}
			wantNormalID, err = res.LastInsertId()
			if err != nil {
				return err
			}
			res, err = stmt.Exec(nowStr, nowStr, `{"type":"slot","id":9002}`, "idle", sameTS)
			if err != nil {
				return err
			}
			wantIdleID, err = res.LastInsertId()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}

		// Gate allows only subject 9001 (after page boundary in normal).
		q.SetGate(subjectHoldGate{allowID: 9001})
		j, ok, err := q.claim(ctx, "")
		if err != nil || !ok {
			t.Fatalf("claim normal past page boundary: ok=%v err=%v", ok, err)
		}
		if j.ID != wantNormalID {
			t.Fatalf("got job %d, want %d", j.ID, wantNormalID)
		}

		// Gate now allows only subject 9002 (in idle, after skipping all held normal pages).
		q.SetGate(subjectHoldGate{allowID: 9002})
		j, ok, err = q.claim(ctx, "")
		if err != nil || !ok {
			t.Fatalf("claim idle after held normal pages: ok=%v err=%v", ok, err)
		}
		if j.ID != wantIdleID {
			t.Fatalf("got job %d, want %d", j.ID, wantIdleID)
		}
	})
}

func seedQueuedJobs(b *testing.B, s *database.Store, readyCount, futureCount int, prio string) {
	b.Helper()
	now := time.Now().UTC()
	nowStr := database.FormatTime(now)
	pastBase := now.Add(-time.Hour)
	futureBase := now.Add(time.Hour)
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		stmt, err := tx.Prepare(`INSERT INTO jobs(
			created_at, created_by, updated_at, updated_by,
			kind, subject, params, priority, state, run_after, asked_by
		) VALUES (?, '{"kind":"system"}', ?, '{"kind":"system"}', 'search_slot', ?, '{}', ?, 'queued', ?, '{"kind":"system"}')`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for i := 0; i < readyCount; i++ {
			subj := fmt.Sprintf(`{"type":"slot","id":%d}`, i+1)
			runAfter := database.FormatTime(pastBase.Add(time.Duration(i) * time.Millisecond))
			if _, err := stmt.Exec(nowStr, nowStr, subj, prio, runAfter); err != nil {
				return err
			}
		}
		for i := 0; i < futureCount; i++ {
			subj := fmt.Sprintf(`{"type":"slot","id":%d}`, readyCount+i+1)
			runAfter := database.FormatTime(futureBase.Add(time.Duration(i) * time.Millisecond))
			if _, err := stmt.Exec(nowStr, nowStr, subj, prio, runAfter); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

func BenchmarkClaimWithBacklog(b *testing.B) {
	s, err := database.Open(b.TempDir(), database.Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	seedQueuedJobs(b, s, 2000, 1000, "idle")
	q := New(s, Options{Workers: 1})
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j, ok, err := q.claim(ctx, "")
		if err != nil || !ok {
			b.Fatalf("claim failed: ok=%v err=%v", ok, err)
		}
		err = s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE jobs SET state = 'queued', attempt = 0 WHERE id = ?", j.ID)
			return err
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkClaimGatedDeepSkip(b *testing.B) {
	s, err := database.Open(b.TempDir(), database.Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	seedQueuedJobs(b, s, 1000, 0, "normal")
	q := New(s, Options{Workers: 1})
	q.SetGate(subjectHoldGate{allowID: 1000})
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		j, ok, err := q.claim(ctx, "")
		if err != nil || !ok {
			b.Fatalf("gated claim failed: ok=%v err=%v", ok, err)
		}
		err = s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE jobs SET state = 'queued', attempt = 0 WHERE id = ?", j.ID)
			return err
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}
