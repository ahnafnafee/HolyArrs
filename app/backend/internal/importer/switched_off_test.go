package importer

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// setSeen gives the one download of a store its file list, as the poll saves it.
func setSeen(t *testing.T, s *database.Store, files ...domain.SeenFile) {
	t.Helper()
	b, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	alsoExec(t, showWorld{s: s}, "UPDATE downloads SET files_seen = ?", string(b))
}

func seenAt(name string, progress float64, priority int) domain.SeenFile {
	return domain.SeenFile{Name: name, Size: 2048, Progress: progress, Priority: priority}
}

// A file switched off in qBittorrent can lie there at its full size with
// holes in it. The rest of the season comes in, and its episode is wanted.
func TestSwitchedOffEpisodeIsNotImported(t *testing.T) {
	for name, progress := range map[string]float64{"70% here": 0.7, "no whole piece yet": 0} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2, 3}, ep(1), ep(2), ep(3))
			setSeen(t, w.s, seenAt(packName+"/"+ep(1), 1, 1), seenAt(packName+"/"+ep(2), progress, 0), seenAt(packName+"/"+ep(3), 1, 1))
			var again []int64
			im := &Importer{Store: w.s, OnRejected: func(_ context.Context, id int64) { again = append(again, id) }}
			if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			for n := 1; n <= 3; n++ {
				if sl := w.slot(t, n); (sl.FileID != nil) != (n != 2) || n == 2 && sl.State != mediafiles.SlotWanted {
					t.Errorf("E%d is %s, has a file: %v", n, sl.State, sl.FileID != nil)
				}
			}
			if len(again) != 1 || again[0] != w.slots[2] {
				t.Errorf("searched again: %v", again)
			}
		})
	}
}

// Files left on, finished ones switched off later, and Downloaders that tell
// no priority come in as before.
func TestSwitchedOffRuleLeavesOtherFilesAlone(t *testing.T) {
	for name, f := range map[string]struct {
		adapter string
		seen    [2]domain.SeenFile
	}{
		"switched off once finished":          {"qbittorrent", [2]domain.SeenFile{seenAt(ep(1), 1, 1), seenAt(ep(2), 1, 0)}},
		"an old list, both switched on":       {"qbittorrent", [2]domain.SeenFile{seenAt(ep(1), 0.2, 1), seenAt(ep(2), 0.1, 1)}},
		"no progress and no priority at all":  {"qbittorrent", [2]domain.SeenFile{seenAt(ep(1), 0, 0), seenAt(ep(2), 0, 0)}},
		"a list stored without priorities":    {"deluge", [2]domain.SeenFile{seenAt(ep(1), 0.2, 0), seenAt(ep(2), 0.1, 0)}},
		"an old list from another Downloader": {"aria2", [2]domain.SeenFile{seenAt(ep(1), 0.2, 0), seenAt(ep(2), 0.1, 0)}},
	} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2}, ep(1), ep(2))
			for i := range f.seen {
				f.seen[i].Name = packName + "/" + f.seen[i].Name
			}
			setSeen(t, w.s, f.seen[:]...)
			alsoExec(t, w, "UPDATE downloaders SET adapter = ?", f.adapter)
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			for n := 1; n <= 2; n++ {
				if sl := w.slot(t, n); sl.FileID == nil {
					t.Errorf("E%d was not imported: %+v", n, sl)
				}
			}
		})
	}
}

// Most of a pack switched off is not a Release that lied about its size.
func TestSwitchedOffFilesStillCountForTheClaimedSize(t *testing.T) {
	w := showSetup(t, []int{1, 2, 3, 4}, ep(1), ep(2), ep(3), ep(4))
	setFake(t, w.s, "import_size_floors", "true")
	const size = 2 << 20
	var seen []domain.SeenFile
	for n := 1; n <= 4; n++ {
		write(t, filepath.Join(w.dl, packName, ep(n)), size)
		f := seenAt(packName+"/"+ep(n), 1, 1)
		if f.Size = size; n > 1 {
			f.Size, f.Progress, f.Priority = 8*size, 0.1, 0
		}
		seen = append(seen, f)
	}
	setSeen(t, w.s, seen...)
	d, dr := domain.Download{FilesSeen: seen}, domain.Downloader{Adapter: "qbittorrent"}
	files, _ := packReady(d, dr, false)
	cands, _ := candidates(w.dl, files)
	if len(cands) != 1 {
		t.Fatalf("%d files are left, want 1", len(cands))
	}
	fakes := (&Importer{Store: w.s}).refuseFakes(context.Background(), w.s.Read())
	if why := fakes.claimMismatch(25*size, cands); why == "" {
		t.Fatal("the test proves nothing: one file alone is not called a fake")
	}
	if why := fakes.claimMismatch(25*size, claimSet(d, dr, cands, false)); why != "" {
		t.Fatal(why)
	}
}

// The good copy in place stays, and Review does not offer the broken file.
func TestSwitchedOffMovieKeepsTheCopyInPlace(t *testing.T) {
	const old, now = "Dune.Part.Two.2024.720p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS"
	for name, seen := range map[string][]domain.SeenFile{
		"the movie only":       {seenAt(now+".mkv", 0.7, 0), seenAt("notes.nfo", 1, 1)},
		"every file, one file": {seenAt(now+".mkv", 0.7, 0)},
		"a bonus video is on":  {seenAt(now+".mkv", 0.7, 0), {Name: "Dune.Part.Two.2024.1080p.Featurette.mkv", Size: 1024, Progress: 1, Priority: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			w, _, oldID := upgradeWorld(t, now, now, old)
			setSeen(t, w.s, seen...)
			write(t, filepath.Join(w.dl, "Dune.Part.Two.2024.1080p.Featurette.mkv"), 1024)
			im := &Importer{Store: w.s}
			if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if sl := slotOf(t, w); sl.FileID == nil || *sl.FileID != oldID || sl.State != mediafiles.SlotNeedsADecision || ptrText(sl.LastReason) != NotPresentYetWhy {
				t.Fatalf("slot %s, file %v, %s", sl.State, sl.FileID, ptrText(sl.LastReason))
			}
			if f := im.ReviewFile(context.Background(), w.dlID); f != "" {
				t.Fatalf("Review offers %s", f)
			}
		})
	}
}

// Of two copies in one torrent, the finished one is taken although the one
// switched off is bigger.
func TestSwitchedOffBiggerCopyLeavesTheFinishedOne(t *testing.T) {
	w := showSetup(t, []int{1}, ep(1), "Copper.Valley.S01E01.2160p.WEB.H265-HOLYARRS.mkv")
	big := seenAt(packName+"/Copper.Valley.S01E01.2160p.WEB.H265-HOLYARRS.mkv", 0.3, 0)
	big.Size = 4096
	setSeen(t, w.s, seenAt(packName+"/"+ep(1), 1, 1), big)
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" || w.slot(t, 1).FileID == nil {
		t.Fatalf("import %+v %v", imp, err)
	}
}

func TestSwitchedOffTrackIsNotImported(t *testing.T) {
	w := albumSetup(t, 1, "01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac")
	setSeen(t, w.s, seenAt(albumRel+"/01 - Dawn.flac", 1, 1), seenAt(albumRel+"/02 - Glass River.flac", 0.7, 0), seenAt(albumRel+"/03 - Night Train.flac", 1, 1))
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	for i, want := range []mediafiles.SlotState{mediafiles.SlotInLibrary, mediafiles.SlotWanted, mediafiles.SlotInLibrary} {
		if got := w.state(t, i); got != want {
			t.Errorf("track %d is %s, want %s", i+1, got, want)
		}
	}
}

// Every episode switched off: a person decides, and the reason is not that
// HolyArrs can't read the files.
func TestSwitchedOffWholePackGoesToReview(t *testing.T) {
	w := showSetup(t, []int{1, 2}, ep(1), ep(2))
	setSeen(t, w.s, seenAt(packName+"/"+ep(1), 0.7, 0), seenAt(packName+"/"+ep(2), 0.2, 0))
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	if sl := w.slot(t, 1); sl.FileID != nil || sl.State != mediafiles.SlotNeedsADecision || ptrText(sl.LastReason) != noEpisodeWhy {
		t.Fatalf("slot %s: %s", sl.State, ptrText(sl.LastReason))
	}
}

// A bonus video left on is not taken for the only episode of the download.
func TestSwitchedOffEpisodeIsNotReplacedByABonusVideo(t *testing.T) {
	const bonus = "making-of.mkv"
	for name, off := range map[string]bool{"switched off": true, "the bonus video alone": false} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1}, ep(1), bonus)
			alsoExec(t, w, "UPDATE releases SET name = ?", "Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS")
			seen := []domain.SeenFile{seenAt(packName+"/"+bonus, 1, 1)}
			if off {
				seen = append(seen, seenAt(packName+"/"+ep(1), 0.7, 0))
			}
			setSeen(t, w.s, seen...)
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := w.slot(t, 1).FileID != nil; got == off {
				t.Fatalf("E01 has a file: %v", got)
			}
		})
	}
}

// Transmission, Deluge and rTorrent say which files are off too.
func TestSwitchedOffInEveryDownloaderThatTells(t *testing.T) {
	for _, adapter := range tellsSwitchedOff {
		t.Run(adapter, func(t *testing.T) {
			w := showSetup(t, []int{1, 2}, ep(1), ep(2))
			setSeen(t, w.s, seenAt(packName+"/"+ep(1), 1, 1), seenAt(packName+"/"+ep(2), 0.7, 0))
			alsoExec(t, w, "UPDATE downloaders SET adapter = ?", adapter)
			if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
				t.Fatal(err)
			}
			if one, two := w.slot(t, 1), w.slot(t, 2); one.FileID == nil || two.FileID != nil || two.State != mediafiles.SlotWanted {
				t.Fatalf("E1 has a file: %v, E2 %s, has a file: %v", one.FileID != nil, two.State, two.FileID != nil)
			}
		})
	}
}
