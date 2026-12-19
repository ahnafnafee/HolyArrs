package importer

import (
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// noteUnmatched says on the import event which files fit no episode.
func noteUnmatched(e *domain.Event, plan []mediafiles.PlanStep) {
	left := unmatchedFiles(plan)
	if len(left) == 0 {
		return
	}
	e.Summary += "; no episode fits " + strings.Join(left, ", ") + ", so the download stays"
	e.Data["unmatched_files"] = left
}
