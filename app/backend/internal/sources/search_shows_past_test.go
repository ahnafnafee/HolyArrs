package sources

import (
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestHandleSeason_TakesRunOneEpisodeLonger(t *testing.T) {
	const name = "Copper.Valley.S01E01-E04.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(url.Values) []string { return []string{name} }}
	f := seedShow(t, ts.start(t), nil)
	sr := &Searcher{Store: f.s}
	j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	r := relByName(t, f.fixture, name)
	if j.State != "done" || r.State != "chosen" || len(PickSlots(r)) != 3 || !hasCode(r, "match.episode_past_end") {
		t.Fatalf("job %s, release %s %v %v", j.State, r.State, PickSlots(r), reasonCodes(r))
	}
}
