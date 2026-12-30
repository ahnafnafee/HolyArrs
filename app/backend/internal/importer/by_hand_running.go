package importer

import (
	"context"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

var byHand atomic.Int32

// ByHandRunning counts the imports a person or a watched folder started that
// place files right now or wait for their turn to. They have no Job, so
// nothing in the database says it.
func ByHandRunning() int { return int(byHand.Load()) }

// byHandStarts counts one more until the returned func is called.
func byHandStarts() func() {
	byHand.Add(1)
	return func() { byHand.Add(-1) }
}

// RunningTitle names the title of the import that runs right now, or "" when
// it can't be told.
func RunningTitle(ctx context.Context, q database.Querier) string {
	id, err := jobs.RunningSubject(ctx, q, KindImport)
	if err != nil || id == 0 {
		return ""
	}
	var d domain.Download
	if database.Get(ctx, q, "downloads", id, &d) != nil || len(d.SlotIDs) == 0 {
		return ""
	}
	_, name, _, err := mediafiles.SlotNames(ctx, q, d.SlotIDs[0])
	if err != nil {
		return ""
	}
	return name
}
