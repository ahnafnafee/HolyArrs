package downloads

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLabSeedGoalPush hands the lab qBittorrent a Source's goal and reads it
// back, with qBittorrent's own share limits.
func TestLabSeedGoalPush(t *testing.T) {
	key := os.Getenv("HOLYARRS_LAB_QBIT_KEY")
	if key == "" {
		t.Skip("HOLYARRS_LAB_QBIT_KEY not set (run through labctl qbt-apikey)")
	}
	base := os.Getenv("HOLYARRS_LAB_QBIT")
	if base == "" {
		base = "http://127.0.0.1:18708"
	}
	ctx := context.Background()
	q := NewQbittorrentKey(base, key, nil)
	id, err := q.Add(ctx, AddRequest{URL: "http://fake-indexer/dune-part-two.torrent", Category: "holyarrs-labtest", SavePath: "/data/downloads/incomplete/holyarrs-labtest", InfoHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = q.Remove(context.Background(), id, true) }()
	if err := q.SetShareLimits(ctx, []string{id}, ShareLimits{Ratio: 1.5, SeedingMinutes: 90, InactiveMinutes: -2}); err != nil {
		t.Fatal(err)
	}
	var got *ShareLimits
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && got == nil; time.Sleep(500 * time.Millisecond) {
		all, _ := q.ListAll(ctx)
		for _, j := range all {
			if j.ID == id && j.Limits != nil && j.Limits.Ratio == 1.5 {
				got = j.Limits
			}
		}
	}
	if got == nil || got.SeedingMinutes != 90 || got.InactiveMinutes != -2 {
		t.Fatalf("limits read back: %+v", got)
	}
	g, err := q.globalShareLimits(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("qBittorrent own limits: %+v; torrent limits: %+v", g, *got)
}
