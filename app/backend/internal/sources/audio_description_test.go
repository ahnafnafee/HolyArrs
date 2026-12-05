package sources

import (
	"context"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestAudioDescriptionCanBeChosenExplicitly(t *testing.T) {
	const described = "Dune.Part.Two.2024.1080p.WEB-DL.Audio.Description-GROUP"
	const normal = "Dune.Part.Two.2024.1080p.WEB-DL-GROUP"
	ts := &tvServer{answer: func(url.Values) []string { return []string{described, normal} }}
	f := seed(t, ts.start(t))
	sr := &Searcher{Store: f.s}
	j := runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, map[string]any{"by_hand": true, "choose": false})
	if j.State != "done" {
		t.Fatalf("search: %s %+v", j.State, j.Error)
	}
	ad := relByName(t, f, described)
	if ad.State != "passed_over" || !hasCode(ad, "rank.lost") {
		t.Fatalf("Audio Description: %s %v", ad.State, reasonCodes(ad))
	}
	if r := relByName(t, f, normal); r.State == "passed_over" || r.State == "refused" {
		t.Fatalf("normal release: %s %v", r.State, reasonCodes(r))
	}
	choice, err := sr.Choose(context.Background(), ad.ID, f.slotID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if choice.ReleaseID != ad.ID || choice.Forced {
		t.Fatalf("explicit choice: %+v", choice)
	}
}
