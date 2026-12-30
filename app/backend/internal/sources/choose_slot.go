package sources

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// searchedSlot is the Slot a search_slot Job looked for when it found rel, or 0.
func searchedSlot(ctx context.Context, db *sql.DB, rel domain.Release) int64 {
	if rel.JobID == nil {
		return 0
	}
	var job domain.Job
	if err := database.Get(ctx, db, "jobs", *rel.JobID, &job); err != nil || job.Kind != jobs.KindSearchSlot || job.Subject == nil || job.Subject.Type != "slot" {
		return 0
	}
	return job.Subject.ID
}
