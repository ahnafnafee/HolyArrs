package sources

import (
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Only the episode searches queued after an empty season search wait behind
// other work; searches by hand, a single wanted episode, a season still airing
// and packs taken a few episodes at a time keep normal priority.
func TestSeasonFallbackSearchesWait(t *testing.T) {
	for _, c := range []struct {
		name         string
		hand, window bool
		inLib        []string
		want         string
		season       int
	}{{name: "season search found nothing", want: "idle,idle,idle"}, {name: "by hand", hand: true, want: "normal,normal,normal"},
		{name: "one new episode wanted", inLib: []string{"S01E01", "S01E02"}, want: "normal"},
		{name: "few-at-a-time packs", window: true, want: "normal,normal"},
		{name: "season still airing", season: 2, want: "normal"}} {
		t.Run(c.name, func(t *testing.T) {
			ts := &tvServer{answer: func(url.Values) []string { return nil }}
			f := seedShow(t, ts.start(t), func(label string, sl *mediafiles.Slot) {
				for _, l := range c.inLib {
					if l == label {
						sl.State = mediafiles.SlotInLibrary
					}
				}
			})
			if c.window {
				packWindowShow(t, f)
			}
			p := map[string]any{"version_id": f.verID}
			if c.hand {
				p["by_hand"] = true
			}
			j := runKind(t, f.fixture, &Searcher{Store: f.s, PackReady: ready(true)}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[max(c.season, 1)]}, p)
			var got string
			_ = f.s.Read().QueryRow("SELECT coalesce(group_concat(priority),'') FROM jobs WHERE kind = ?", jobs.KindSearchSlot).Scan(&got)
			if got != c.want {
				t.Errorf("priorities %q want %q (%+v)", got, c.want, j.Result)
			}
		})
	}
}
