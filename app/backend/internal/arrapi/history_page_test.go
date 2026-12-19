package arrapi

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// One page of History names the releases of that page only, however long
// the History is.
func TestHistoryPageCostFollowsThePage(t *testing.T) {
	r := historyRig(t, 1000)
	allocs := testing.AllocsPerRun(3, func() { r.get("history?page=1&pageSize=10") })
	t.Logf("allocs per page: %.0f", allocs)
	if allocs > 60000 {
		t.Fatalf("a 10-row page made %.0f allocations", allocs)
	}
}

func BenchmarkHistoryPage5000(b *testing.B) {
	r := historyRig(b, 5000)
	b.ReportAllocs()
	for b.Loop() {
		r.get("history?page=1&pageSize=10")
	}
}

func historyRig(t testing.TB, n int) *pinRig {
	r := newPinRig(t)
	title, _ := r.show("Phone Show", "4242", true, 1, func(k int) string { return pinDay(-k) })
	for range n {
		e := domain.Event{Kind: "download_sent", TitleID: &title, Summary: "Sent", Data: map[string]any{"release": "Phone.Show.S01E01.1080p.WEB-DL.x264-GRP"}}
		if err := r.st.AddEvent(context.Background(), &e); err != nil {
			t.Fatal(err)
		}
	}
	return r
}
