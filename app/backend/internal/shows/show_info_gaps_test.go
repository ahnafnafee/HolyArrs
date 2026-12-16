package shows

import (
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Gaps counts aired episodes without a file whether or not they are kept up to date.
func TestTallyGapsIgnoresKeep(t *testing.T) {
	now := time.Now()
	past := sql.NullString{String: now.Add(-time.Hour).UTC().Format(database.TimeLayout), Valid: true}
	future := sql.NullString{String: now.Add(time.Hour).UTC().Format(database.TimeLayout), Valid: true}
	ss := &SeasonSummary{}
	ss.tally(past, "", false, string(mediafiles.SlotWanted), false, now)
	ss.tally(past, "", true, string(mediafiles.SlotWanted), false, now)
	ss.tally(future, "", false, string(mediafiles.SlotWanted), false, now)
	ss.tally(past, "", false, string(mediafiles.SlotInLibrary), true, now)
	if ss.Gaps != 2 || ss.Missing != 1 {
		t.Fatalf("gaps %d missing %d", ss.Gaps, ss.Missing)
	}
}

// Gaps uses the same states the episode list shows under Missing, so a show's
// count never says 0 while its list has episodes, or the other way round.
func TestTallyGapsMatchesListStates(t *testing.T) {
	now := time.Now()
	past := sql.NullString{String: now.Add(-time.Hour).UTC().Format(database.TimeLayout), Valid: true}
	ss := &SeasonSummary{}
	for _, st := range []mediafiles.SlotState{mediafiles.SlotSearching, mediafiles.SlotHeld, mediafiles.SlotRejected} {
		ss.tally(past, "", false, string(st), false, now)
	}
	for _, st := range []mediafiles.SlotState{mediafiles.SlotNotOutYet, mediafiles.SlotRemoved, mediafiles.SlotNone, mediafiles.SlotBetterWanted} {
		ss.tally(past, "", false, string(st), false, now)
	}
	if ss.Gaps != 3 {
		t.Fatalf("gaps %d, want 3", ss.Gaps)
	}
}
