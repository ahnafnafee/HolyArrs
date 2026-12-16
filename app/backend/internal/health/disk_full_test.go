package health

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Each day the disk loses 1 GB; after a week of readings the pace is known.
func TestDiskFullDate(t *testing.T) {
	w := newWorld(t)
	w.free = 20 << 30
	key := ""
	for day := 1; day <= 7; day++ {
		cs := w.run(t)
		for k := range cs {
			if strings.HasPrefix(k, "disk_space:") {
				key = k
			}
		}
		days, ok := daysToFull(context.Background(), w.s.Read(), w.lib, w.free, w.now)
		if day < 7 {
			if ok || cs[key].State != OK {
				t.Fatalf("day %d: %d days, state %s: a week of readings is needed", day, days, cs[key].State)
			}
			w.now = w.now.Add(24 * time.Hour)
			w.free -= 1 << 30
			continue
		}
		if !ok || days < 14 || days > 15 {
			t.Fatalf("days %d ok %v, want about 14", days, ok)
		}
	}
	w.exec(t, "INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('this_app', 'health_full_days', '30', '', '{}', '', '{}')")
	// The same folder's disk again under another folder: warned once.
	w.exec(t, "INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) SELECT created_at, created_by, updated_at, updated_by, ?, kind, label, health, same_disk_as FROM library_folders", t.TempDir())
	warned := 0
	for k, c := range w.run(t) {
		if strings.HasPrefix(k, "disk_space:") && c.State == Warning {
			warned++
			if !strings.Contains(c.Message, "Days until it is full") {
				t.Fatal(c.Message)
			}
		}
	}
	if warned != 1 {
		t.Fatalf("%d warnings for one disk", warned)
	}
}

func TestDiskNotFillingHasNoDate(t *testing.T) {
	w := newWorld(t)
	for range 10 {
		w.run(t)
		w.now = w.now.Add(24 * time.Hour)
		w.free += 1 << 30
	}
	if days, ok := daysToFull(context.Background(), w.s.Read(), w.lib, w.free, w.now); ok {
		t.Fatalf("a disk getting emptier is full in %d days", days)
	}
}

// One-off changes neither make a date nor hide the pace.
func TestDiskPaceIgnoresOneOffs(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		free func(ago int) int64
		want bool
	}{
		{"a share missing today", func(ago int) int64 {
			if ago == 0 {
				return 1 << 30
			}
			return 500 << 30
		}, false},
		{"moved to a smaller disk", func(ago int) int64 {
			if ago < 8 {
				return 100 << 30
			}
			return 900 << 30
		}, false},
		{"a clean-up halfway", func(ago int) int64 {
			if ago < 10 {
				return 200<<30 + int64(ago)<<30
			}
			return 50<<30 + int64(ago)<<30
		}, true},
		{"downloads once a week", func(ago int) int64 { return 100<<30 + int64((ago+6)/7)*10<<30 }, true},
	} {
		w := newWorld(t)
		for ago := range 20 {
			w.exec(t, "INSERT INTO disk_readings VALUES ('d', ?, ?)", now.AddDate(0, 0, -ago).Format(time.DateOnly), c.free(ago))
		}
		if days, ok := daysToFull(context.Background(), w.s.Read(), "d", c.free(0), now); ok != c.want {
			t.Errorf("%s: %d days, date %v, want %v", c.name, days, ok, c.want)
		}
	}
}
