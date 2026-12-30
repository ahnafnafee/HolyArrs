//go:build lab

package downloads

import (
	"context"
	"os"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestLabPauseSupersededPack checks the #2581 case against a real
// qBittorrent: a season pack stuck on metadata whose two episodes were each
// grabbed again on their own. Both replacements must read as ready, the pack
// as still stuck and public, and pausing the pack must leave both
// replacements running.
func TestLabPauseSupersededPack(t *testing.T) {
	base := os.Getenv("HOLYARRS_LAB_QBIT")
	if base == "" {
		base = "http://qbittorrent:8090"
	}
	q := NewQbittorrent(base, nil)
	ctx := context.Background()
	h, err := q.Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("qBittorrent %s", h.Version)
	const cat = "holyarrs-lab2581"
	const packHash = "2581aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	reps := []string{"2581bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "2581cccccccccccccccccccccccccccccccccccc"}
	for _, x := range append([]string{packHash}, reps...) {
		if _, err := q.Add(ctx, AddRequest{URL: "magnet:?xt=urn:btih:" + x + "&dn=lab2581.S01", Category: cat,
			SavePath: "/data/downloads/incomplete/" + cat, InfoHash: x}); err != nil {
			t.Fatal(err)
		}
		defer func(id string) { _ = q.Remove(context.Background(), id, true) }(x)
	}
	time.Sleep(3 * time.Second)

	j, err := q.Get(ctx, packHash)
	if err != nil {
		t.Fatal(err)
	}
	p, err := q.Properties(ctx, packHash)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("pack: state %s detail %s size %d private %v", j.State, j.Detail, j.Size, p.Private)
	if p.Private == nil || *p.Private || p.Speed != 0 || p.UpSpeed != 0 || p.DoneAt != nil || p.SeedingTime != 0 {
		t.Fatalf("properties would skip the pause: %+v", p)
	}
	started := time.Unix(j.AddedAt, 0).Add(time.Minute)
	old := domain.Download{ExternalID: packHash, Category: cat, StartedAt: &started, UpdatedAt: time.Now().Add(time.Hour),
		SlotIDs: []int64{1, 2}}
	if !stillStuck(old, j, p, false) {
		t.Fatalf("a metadata-stuck pack does not read as stuck: %+v", j)
	}
	for _, r := range reps {
		n, err := q.Get(ctx, r)
		if err != nil || !replacementReady(n) {
			t.Fatalf("episode replacement %s not ready: %+v %v", r, n, err)
		}
	}
	if err := q.PauseItem(ctx, packHash); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	j, _ = q.Get(ctx, packHash)
	t.Logf("after pause: pack %s/%s", j.State, j.Detail)
	if j.Detail != "stoppedDL" && j.Detail != "pausedDL" {
		t.Fatalf("pack not paused in a state pausedRetry knows: %s", j.Detail)
	}
	for _, r := range reps {
		n, _ := q.Get(ctx, r)
		t.Logf("replacement %s: %s/%s", r[:8], n.State, n.Detail)
		if n.Detail == "stoppedDL" || n.Detail == "pausedDL" {
			t.Fatalf("replacement %s was paused too", r)
		}
	}
}
