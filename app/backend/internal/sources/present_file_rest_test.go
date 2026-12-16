package sources

import (
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A season search that finds nothing keeps an episode whose present file has
// no readable quality out of Missing (#1744); the empty ones stay wanted.
func TestHandleSeason_NothingFoundKeepsUnscoredCopy(t *testing.T) {
	ts := &tvServer{answer: func(url.Values) []string { return nil }}
	f := seedShow(t, ts.start(t), nil)
	for l, id := range f.slots {
		if l[:3] == "S01" {
			exec(t, f.fixture, "UPDATE slots SET state = 'wanted' WHERE id = ?", id)
		}
	}
	addFile(t, f, f.slots["S01E01"], "holiday clip")
	runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	if st := f.state(t, "S01E01"); st != mediafiles.SlotBetterWanted {
		t.Errorf("episode with a file: %s, want better_wanted", st)
	}
	if st := f.state(t, "S01E02"); st != mediafiles.SlotWanted {
		t.Errorf("empty episode: %s, want wanted", st)
	}
}

// The same for an album search: the track with a file looks for a better copy.
func TestAlbumSearch_NothingFoundKeepsUnscoredCopy(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string { return nil }}
	f := seedArtist(t, ms.start(t))
	for _, l := range ltaTracks {
		exec(t, f.fixture, "UPDATE slots SET state = 'wanted' WHERE id = ?", f.slots[l])
	}
	addFile(t, showFix{fixture: f.fixture, verID: f.verID}, f.slots[ltaTracks[0]], "holiday clip")
	exec(t, f.fixture, "UPDATE files SET relative_path = 'Low Tide Atlas/clip.xyz' WHERE id = (SELECT file_id FROM slots WHERE id = ?)", f.slots[ltaTracks[0]])
	if j := f.albumJob(t, &Searcher{Store: f.s}, lta, nil); j.State != "done" {
		t.Fatalf("job %s", j.State)
	}
	if st := f.state(t, ltaTracks[0]); st != mediafiles.SlotBetterWanted {
		t.Errorf("track with a file: %s, want better_wanted", st)
	}
	if st := f.state(t, ltaTracks[1]); st != mediafiles.SlotWanted {
		t.Errorf("empty track: %s, want wanted", st)
	}
}
