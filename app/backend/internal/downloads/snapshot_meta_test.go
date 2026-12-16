package downloads

import (
	"fmt"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestStoreMetaTotalsAndHasDownloading(t *testing.T) {
	var nilStore *Store
	if m := nilStore.Meta(1); m != (SnapshotMeta{}) {
		t.Fatalf("nil Meta = %+v", m)
	}
	if nilStore.HasDownloading(1) {
		t.Fatal("nil HasDownloading should be false")
	}
	if down, up := nilStore.Totals(); down != 0 || up != 0 {
		t.Fatalf("nil Totals = (%d, %d)", down, up)
	}

	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	s := &Store{Floor: 2 * time.Second, Now: func() time.Time { return now }}
	d := domain.Downloader{ID: 1, Name: "qbit"}

	// Missing client parity.
	if got, want := s.Meta(1), s.Current(1).Meta(); got != want {
		t.Fatalf("missing Meta = %+v, want %+v", got, want)
	}
	if h := syncHealth(d, s.Meta(1)); h.Health != "waiting" || h.Stale {
		t.Fatalf("missing syncHealth = %+v", h)
	}

	// Stale rows loaded at startup (ReadAt is zero, ItemCount > 0).
	s.Load(1, []Job{{ID: "a", State: StateDownloading, Speed: 500, UpSpeed: 200}})
	if got, want := s.Meta(1), s.Current(1).Meta(); got != want {
		t.Fatalf("stale Meta = %+v, want %+v", got, want)
	}
	if h := syncHealth(d, s.Meta(1)); h.Health != "checking" || !h.Stale {
		t.Fatalf("stale syncHealth = %+v", h)
	}
	if !s.HasDownloading(1) {
		t.Fatal("HasDownloading should be true for stale downloading item")
	}
	if down, up := s.Totals(); down != 0 || up != 0 {
		t.Fatalf("stale Totals = (%d, %d), want (0, 0)", down, up)
	}

	// Fresh read on client 1, stale/unfresh read on client 2.
	s.Running(1, true)
	s.SetShared(1, true)
	s.Update(1, 3, []Job{
		{ID: "a", State: StateDownloading, Speed: 1000, UpSpeed: 100},
		{ID: "b", State: StateFinished, Speed: 9999, UpSpeed: 250},
		{ID: "c", State: StatePaused, Speed: 8888, UpSpeed: 50},
	}, now)
	s.Update(2, 1, []Job{
		{ID: "x", State: StateDownloading, Speed: 7000, UpSpeed: 700},
	}, now.Add(-time.Minute))

	if got, want := s.Meta(1), s.Current(1).Meta(); got != want {
		t.Fatalf("fresh Meta = %+v, want %+v", got, want)
	}
	if got, want := s.Meta(2), s.Current(2).Meta(); got != want {
		t.Fatalf("unfresh Meta = %+v, want %+v", got, want)
	}
	if !s.HasDownloading(1) || !s.HasDownloading(2) {
		t.Fatal("HasDownloading should match stored item states for both fresh and unfresh clients")
	}

	// Totals must match summing Current(id).Items across all clients.
	var wantDown, wantUp int64
	for id := range s.Revs() {
		for _, j := range s.Current(id).Items {
			if j.State == StateDownloading {
				wantDown += j.Speed
			}
			wantUp += j.UpSpeed
		}
	}
	gotDown, gotUp := s.Totals()
	if gotDown != wantDown || gotUp != wantUp || gotDown != 1000 || gotUp != 400 {
		t.Fatalf("Totals = (%d, %d), want (%d, %d)", gotDown, gotUp, wantDown, wantUp)
	}

	// Failed + fallback flags parity.
	s.Fail(1, 4)
	if got, want := s.Meta(1), s.Current(1).Meta(); got != want {
		t.Fatalf("failed Meta = %+v, want %+v", got, want)
	}
	if h := syncHealth(d, s.Meta(1)); h.Health != "offline" || !h.Stale {
		t.Fatalf("failed syncHealth = %+v", h)
	}
	s.SetFallback(1, true)
	if got, want := s.Meta(1), s.Current(1).Meta(); got != want {
		t.Fatalf("fallback Meta = %+v, want %+v", got, want)
	}
	if h := syncHealth(d, s.Meta(1)); h.Health != "degraded" || !h.Stale {
		t.Fatalf("fallback syncHealth = %+v", h)
	}

	// Client with no downloading items.
	s.Update(3, 1, []Job{{ID: "seed", State: StateFinished, UpSpeed: 300}}, now)
	if s.HasDownloading(3) {
		t.Fatal("HasDownloading should be false when no item is downloading")
	}
}

func makeSeededStore(clients, itemsPerClient int) *Store {
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	s := &Store{Floor: 2 * time.Second, Now: func() time.Time { return now }}
	for cid := 1; cid <= clients; cid++ {
		jobs := make([]Job, itemsPerClient)
		for i := range jobs {
			st := StateFinished
			var sp int64
			if i == itemsPerClient-1 {
				st = StateDownloading
				sp = 1024
			}
			jobs[i] = Job{
				ID:      fmt.Sprintf("hash-%d-%05d", cid, i),
				Name:    fmt.Sprintf("Release.Title.%d.%05d", cid, i),
				State:   st,
				Speed:   sp,
				UpSpeed: 64,
			}
		}
		s.Update(int64(cid), 1, jobs, now)
	}
	return s
}

func TestStoreMetaTotalsHasDownloadingZeroAllocs(t *testing.T) {
	s := makeSeededStore(1, 2000)

	if allocs := testing.AllocsPerRun(20, func() {
		_ = s.Meta(1)
	}); allocs != 0 {
		t.Fatalf("Store.Meta allocated %.1f times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(20, func() {
		_ = s.HasDownloading(1)
	}); allocs != 0 {
		t.Fatalf("Store.HasDownloading allocated %.1f times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(20, func() {
		_, _ = s.Totals()
	}); allocs != 0 {
		t.Fatalf("Store.Totals allocated %.1f times, want 0", allocs)
	}
}

func BenchmarkStoreTotals(b *testing.B) {
	s := makeSeededStore(2, 2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		down, up := s.Totals()
		if down == 0 || up == 0 {
			b.Fatal("unexpected zero totals")
		}
	}
}

func BenchmarkStoreCurrentTotals(b *testing.B) {
	s := makeSeededStore(2, 2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var down, up int64
		for id := range s.Revs() {
			for _, j := range s.Current(id).Items {
				if j.State == StateDownloading {
					down += j.Speed
				}
				up += j.UpSpeed
			}
		}
		if down == 0 || up == 0 {
			b.Fatal("unexpected zero totals")
		}
	}
}
