//go:build lab

package downloads

import (
	"context"
	"os"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// TestLabPauseSuperseded checks the #2510 pause decision against a real
// qBittorrent: a magnet stuck on metadata (no peers: the lab turns DHT off)
// must read as still stuck and public, the replacement as ready, the pause
// must take, and the paused state must be one the paused-retry check knows.
func TestLabPauseSuperseded(t *testing.T) {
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
	const cat = "holyarrs-lab2510"
	const oldHash = "2510aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const newHash = "2510bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	for _, x := range []string{oldHash, newHash} {
		if _, err := q.Add(ctx, AddRequest{URL: "magnet:?xt=urn:btih:" + x + "&dn=lab2510", Category: cat,
			SavePath: "/data/downloads/incomplete/" + cat, InfoHash: x}); err != nil {
			t.Fatal(err)
		}
		defer func(id string) { _ = q.Remove(context.Background(), id, true) }(x)
	}
	time.Sleep(3 * time.Second)

	j, err := q.Get(ctx, oldHash)
	if err != nil {
		t.Fatal(err)
	}
	p, err := q.Properties(ctx, oldHash)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("old: state %s detail %s size %d progress %v limits %+v custom %v private %v psize %d",
		j.State, j.Detail, j.Size, j.Progress, j.Limits, j.customShareRule, p.Private, p.Size)
	if p.Private == nil || *p.Private || p.Speed != 0 || p.UpSpeed != 0 || p.DoneAt != nil || p.SeedingTime != 0 {
		t.Fatalf("properties would skip the pause: %+v", p)
	}
	started := time.Unix(j.AddedAt, 0).Add(time.Minute)
	old := domain.Download{ExternalID: oldHash, Category: cat, Progress: 0, StartedAt: &started, UpdatedAt: time.Now().Add(time.Hour)}
	if !stillStuck(old, j, p, false) {
		t.Fatalf("a metadata-stuck magnet does not read as stuck: %+v", j)
	}
	n, err := q.Get(ctx, newHash)
	if err != nil || !replacementReady(n) {
		t.Fatalf("replacement not ready: %+v %v", n, err)
	}
	if err := q.PauseItem(ctx, oldHash); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	j, _ = q.Get(ctx, oldHash)
	n, _ = q.Get(ctx, newHash)
	t.Logf("after pause: old %s/%s, replacement %s/%s", j.State, j.Detail, n.State, n.Detail)
	if j.Detail != "stoppedDL" && j.Detail != "pausedDL" {
		t.Fatalf("old torrent not paused in a state pausedRetry knows: %s", j.Detail)
	}
	if n.Detail == "stoppedDL" || n.Detail == "pausedDL" {
		t.Fatal("the replacement was paused too")
	}
}
