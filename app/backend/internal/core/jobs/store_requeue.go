package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// RunAgain puts a Job that ends without an error back in the queue to run
// after wait, as the same try: waiting on something else is not a failure.
// The result set so far is kept for the next run.
func (r *Run) RunAgain(wait time.Duration) { r.again = wait }

// end saves how an attempt went, or queues the Job again when it asked to.
func (q *Queue) end(r *Run, j Job, err error, code string, cancelled bool) {
	if err == nil && !cancelled && r.again > 0 {
		q.requeue(j, r.result, r.again)
		return
	}
	q.finish(j, r.result, err, code, cancelled)
}

// requeue is finish for a Job that asked to run again.
func (q *Queue) requeue(j Job, result map[string]any, wait time.Duration) {
	ctx := context.Background()
	now := time.Now().UTC()
	res, err := json.Marshal(result)
	if err != nil || result == nil {
		res = []byte("{}")
	}
	if err := q.s.WriteBookkeeping(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE jobs SET state = 'queued', attempt = attempt - 1, run_after = ?, result = ?, error = NULL, updated_at = ? WHERE id = ?",
			database.FormatTime(now.Add(wait)), string(res), database.FormatTime(now), j.ID)
		return err
	}); err != nil {
		log.Printf("job %s #%d: could not queue it again: %v", j.Kind, j.ID, err)
		return
	}
	var fresh Job
	if database.Get(ctx, q.s.Read(), "jobs", j.ID, &fresh) == nil {
		q.notify(fresh)
	}
}
