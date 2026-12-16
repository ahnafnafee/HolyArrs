package downloads

import (
	"fmt"
	"testing"
	"time"
)

func TestStoreItemFreshAndStale(t *testing.T) {
	t.Parallel()

	var nilStore *Store
	if _, ok := nilStore.Item(1, "abc"); ok {
		t.Fatal("nil store returned an item")
	}

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	st := &Store{Now: func() time.Time { return now }}
	if _, ok := st.Item(1, "abc"); ok {
		t.Fatal("empty store returned an item")
	}

	st.Apply(1, 0, "", []Job{{
		ID:           "abc",
		Name:         "Movie",
		State:        StateDownloading,
		Size:         4096,
		Ratio:        1.5,
		Speed:        500,
		UpSpeed:      200,
		ETA:          30,
		Category:     "films",
		Tags:         []string{"4k"},
		ContentPath:  "/downloads/Movie",
		LastActivity: 1700000000,
	}}, now)

	if _, ok := st.Item(1, ""); ok {
		t.Fatal("empty key returned an item")
	}
	if _, ok := st.Item(1, "missing"); ok {
		t.Fatal("missing key returned an item")
	}

	got, ok := st.Item(1, "abc")
	if !ok {
		t.Fatal("fresh item missing")
	}
	if got.Speed != 500 || got.UpSpeed != 200 || got.ETA != 30 || got.Size != 4096 || got.Ratio != 1.5 || got.Category != "films" {
		t.Fatalf("fresh item mismatch: %+v", got)
	}

	// Advance past the freshness window so Item must zero live rates like Current.
	now = now.Add(time.Hour)
	stale, ok := st.Item(1, "abc")
	if !ok {
		t.Fatal("stale item missing")
	}
	if stale.Speed != 0 || stale.UpSpeed != 0 || stale.ETA != 0 {
		t.Fatalf("stale item kept live rates: speed=%d up=%d eta=%d", stale.Speed, stale.UpSpeed, stale.ETA)
	}
	if stale.Size != 4096 || stale.Ratio != 1.5 || stale.Category != "films" || stale.ContentPath != "/downloads/Movie" || stale.LastActivity != 1700000000 {
		t.Fatalf("stale item dropped static fields: %+v", stale)
	}
}

func TestStoreItemZeroAllocs(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	st := &Store{Now: func() time.Time { return now }}
	jobs := make([]Job, 1000)
	for i := range jobs {
		jobs[i] = Job{
			ID:       fmt.Sprintf("%040x", i+1),
			Name:     fmt.Sprintf("item-%d", i),
			State:    StateFinished,
			Size:     1 << 30,
			SavePath: "/downloads",
		}
	}
	st.Apply(1, 0, "", jobs, now)

	key := jobs[500].ID
	allocs := testing.AllocsPerRun(50, func() {
		j, ok := st.Item(1, key)
		if !ok || j.Size != 1<<30 {
			t.Fatalf("unexpected lookup result: ok=%v size=%d", ok, j.Size)
		}
	})
	if allocs != 0 {
		t.Fatalf("Store.Item allocated %.1f times per call; want 0", allocs)
	}
}
