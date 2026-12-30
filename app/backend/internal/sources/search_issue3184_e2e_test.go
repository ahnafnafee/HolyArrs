package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A Russian tracker's "RU / EN / SxEx" name with "[H.264/1080p]" is chosen: it
// was read with no resolution, so as SD, and refused by 1080p Pick rules.
func TestSearch3184_RussianTrackerNameIsChosen(t *testing.T) {
	const want = "Гангстерленд / MobLand  / S1E2 of 10 (2026) WEB-DL [H.264/1080p]"
	ts := &tvServer{answer: func(url.Values) []string { return []string{want} }}
	f := seedShow(t, ts.start(t), nil)
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET name = 'MobLand', sort_name = 'mobland' WHERE id = ?`, f.titleID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) {}}
	runKind(t, f.fixture, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if r := relByName(t, f.fixture, want); r.State != "chosen" {
		t.Errorf("%s %v", r.State, r.Verdict["reasons"])
	}
}
