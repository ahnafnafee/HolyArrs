package sources

import (
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

// TestPruneJobs_KeepsWhatIsNeeded seeds a Job for every case, oldest first, and
// checks that only old finished Jobs nothing reads are removed.
func TestPruneJobs_KeepsWhatIsNeeded(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	exec(t, f, "DELETE FROM jobs")
	cases := []struct {
		name, kind, subject, key, state string
		days                            int
		release, keep                   bool
	}{
		{name: "old done", kind: "feed_check", state: "done", days: 90},
		{name: "old failed", kind: "feed_check", state: "failed", days: 90, keep: true},
		{name: "old stopped move", kind: "move_title", state: "cancelled", days: 400, keep: true},
		{name: "old done move", kind: "move_title", state: "done", days: 90},
		{name: "newest move", kind: "move_title", state: "done", days: 80, keep: true},
		{name: "old and queued", kind: "feed_check", state: "queued", days: 90, keep: true},
		{name: "just in time", kind: "feed_check", state: "done", days: JobKeepDays - 1, keep: true},
		{name: "newest of a kind", kind: "clean_trash", state: "done", days: 90, keep: true},
		{name: "slot, earlier search", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":1}`, key: "search_slot:1", state: "done", days: 90},
		{name: "slot, search with a Release", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":1}`, key: "search_slot:1", state: "done", days: 85, release: true, keep: true},
		{name: "slot, last search", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":1}`, key: "search_slot:1", state: "done", days: 80, keep: true},
		{name: "slot, stopped search", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":1}`, key: "search_slot:1", state: "cancelled", days: 70, keep: true},
		{name: "another slot's last search", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":2}`, key: "search_slot:2", state: "done", days: 80, keep: true},
		{name: "season's last search", kind: jobs.KindSearchSeason, subject: `{"type":"part","id":1}`, key: "search_season:1", state: "done", days: 80, keep: true},
		{name: "album, earlier search", kind: jobs.KindSearchAlbum, subject: `{"type":"part","id":2}`, key: "search_album:2", state: "done", days: 80},
		{name: "album's last search", kind: jobs.KindSearchAlbum, subject: `{"type":"part","id":2}`, key: "search_album:2", state: "failed", days: 70, keep: true},
		{name: "approved request, searched", kind: jobs.KindSearchMissing, subject: `{"type":"title","id":1}`, key: "search_wanted:1", state: "done", days: 80, keep: true},
		{name: "the title again, another way", kind: jobs.KindSearchMissing, subject: `{"type":"title","id":1}`, key: "scan_then_search:1", state: "done", days: 70, keep: true},
		{name: "all missing", kind: jobs.KindSearchMissing, state: "done", days: 60},
		{name: "recent, one of each kind", kind: jobs.KindSearchMissing, state: "done", days: 1, keep: true},
		{name: "recent slot", kind: jobs.KindSearchSlot, subject: `{"type":"slot","id":3}`, key: "search_slot:3", state: "done", days: 1, keep: true},
		{name: "recent season", kind: jobs.KindSearchSeason, subject: `{"type":"part","id":3}`, state: "done", days: 1, keep: true},
	}
	text := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	ids := make([]int64, len(cases))
	if err := f.s.Write(t.Context(), func(tx *sql.Tx) error {
		for i, c := range cases {
			at := database.FormatTime(time.Now().Add(-time.Duration(c.days) * 24 * time.Hour))
			var ended any = at
			if c.state == "queued" {
				ended = nil
			}
			res, err := tx.Exec(`INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, subject, dedupe_key, state, run_after, ended_at, asked_by)
				VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, ?, ?, '{}')`, at, at, c.kind, text(c.subject), text(c.key), c.state, at, ended)
			if err != nil {
				return err
			}
			ids[i], _ = res.LastInsertId()
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		if c.release {
			rel := addRelease(t, f, c.name, "seen")
			exec(t, f, "UPDATE releases SET job_id = ? WHERE id = ?", ids[i], rel)
		}
	}
	want := 0
	for _, c := range cases {
		if !c.keep {
			want++
		}
	}
	n, err := PruneJobs(t.Context(), f.s, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		var there int
		if err := f.s.Read().QueryRow("SELECT count(*) FROM jobs WHERE id = ?", ids[i]).Scan(&there); err != nil {
			t.Fatal(err)
		}
		if (there == 1) != c.keep {
			t.Errorf("%s: kept %v, want %v", c.name, there == 1, c.keep)
		}
	}
	if n != want {
		t.Errorf("removed %d, want %d", n, want)
	}
	if n, err := PruneJobs(t.Context(), f.s, time.Now()); n != 0 || err != nil {
		t.Errorf("a second pass removed %d, %v", n, err)
	}
}

// More old Jobs than one write takes all go, and the numbers of removed Jobs are
// never given out again.
func TestPruneJobs_ManyInOnePass(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/api")
	exec(t, f, "DELETE FROM jobs")
	exec(t, f, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, state, run_after, ended_at, asked_by)
		SELECT ?, '{}', ?, '{}', 'feed_check', 'done', ?, ?, '{}' FROM n`, 3*jobPruneBatch+7, "2020-01-01T00:00:00Z", "2020-01-01T00:00:00Z", "2020-01-01T00:00:00Z", "2020-01-01T00:00:00Z")
	var top int64
	_ = f.s.Read().QueryRow("SELECT max(id) FROM jobs").Scan(&top)
	if n, err := PruneJobs(t.Context(), f.s, time.Now()); n != 3*jobPruneBatch+6 || err != nil {
		t.Fatalf("removed %d, %v", n, err)
	}
	if id := addSearchJob(t, f); id <= top {
		t.Fatalf("Job %d reuses a number up to %d", id, top)
	}
}
