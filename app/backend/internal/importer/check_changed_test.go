package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// What is placed is what the plugins looked at: a file that changes, or one
// that turns up, while they look stops this import, and the next one asks
// about the download as it is then.
func TestPluginCheckDownloadChangedWhileLooking(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, dir, video string)
	}{
		{"same size, other bytes", func(t *testing.T, _, video string) {
			rewrite(t, video, time.Now().Add(time.Second))
		}},
		{"same size, time put back", func(t *testing.T, _, video string) {
			if runtime.GOOS != "linux" {
				t.Skip("needs the change time")
			}
			fi, err := os.Stat(video)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond) // the change time moves in steps
			rewrite(t, video, fi.ModTime())
		}},
		{"other size", func(t *testing.T, _, video string) {
			if err := os.WriteFile(video, []byte("x"), 0o666); err != nil {
				t.Fatal(err)
			}
		}},
		{"swapped for another file, same time", func(t *testing.T, _, video string) {
			fi, err := os.Stat(video)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(video, video+".old"); err != nil {
				t.Fatal(err)
			}
			copyTo(t, video+".old", video)
			rewrite(t, video, fi.ModTime())
		}},
		{"subtitle turns up", func(t *testing.T, dir, _ string) {
			if err := os.WriteFile(filepath.Join(dir, relName+".en.srt"), []byte("1"), 0o666); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := setup(t)
			video := filepath.Join(w.dl, relName+".mkv")
			asks := 0
			if _, err := SaveSideFiles(context.Background(), w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
				t.Fatal(err)
			}
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
				if asks++; asks == 1 {
					tc.change(t, w.dl, video)
				}
				return CheckAnswer{Answer: CheckPass}
			}}
			ctx, by := context.Background(), domain.Actor{Kind: "job", ID: 1}
			if _, err := im.Import(ctx, w.dlID, false, by); err == nil {
				t.Fatal("imported files the plugin did not look at")
			}
			if entries, _ := os.ReadDir(w.lib); len(entries) > 0 {
				t.Fatalf("library has %d entries", len(entries))
			}
			if _, err := im.Import(ctx, w.dlID, false, by); err != nil || asks != 2 {
				t.Fatalf("next import: asks %d err %v", asks, err)
			}
		})
	}
}

// rewrite flips the first byte of p and sets its time to at.
func rewrite(t *testing.T, p string, at time.Time) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b[0] ^= 1
	if err := os.WriteFile(p, b, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func copyTo(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o666); err != nil {
		t.Fatal(err)
	}
}

// A plugin that answered wait may later answer from what it saw first. When
// the files changed in between, a person decides; when not, it imports.
func TestPluginCheckChangedBetweenWaits(t *testing.T) {
	for _, changed := range []bool{true, false} {
		t.Run(map[bool]string{true: "changed", false: "unchanged"}[changed], func(t *testing.T) {
			w := setup(t)
			answer := CheckWait
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
				return CheckAnswer{Answer: answer, Waiting: []string{"enc"}}
			}}
			ctx, by := context.Background(), domain.Actor{Kind: "job", ID: 1}
			_, err := im.Import(ctx, w.dlID, false, by)
			var busy *ProcessingError
			if !errors.As(err, &busy) || len(busy.Files) == 0 {
				t.Fatalf("first ask: %v", err)
			}
			if changed {
				rewrite(t, filepath.Join(w.dl, relName+".mkv"), time.Now().Add(time.Second))
			}
			answer = CheckPass
			if _, err := im.Import(withWaiting(ctx, busy.Plugins, false, busy.Files), w.dlID, false, by); err != nil {
				t.Fatal(err)
			}
			var sl mediafiles.Slot
			if err := mediafiles.LoadSlot(ctx, w.s.Read(), w.slotID, &sl); err != nil {
				t.Fatal(err)
			}
			want := mediafiles.SlotInLibrary
			if changed {
				want = mediafiles.SlotNeedsADecision
			}
			if sl.State != want {
				t.Fatalf("slot %s (%v), want %s", sl.State, sl.LastReason, want)
			}
		})
	}
}
