package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// While a plugin works, nothing is placed and the Slot keeps downloading.
func TestImportWaitsForPlugin(t *testing.T) {
	w := setup(t)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckWait, Waiting: []string{"enc"}, Reason: "enc: 40%"}
	}}
	_, err := im.Import(context.Background(), w.dlID, false, domain.System)
	var busy *ProcessingError
	if !errors.As(err, &busy) || err.Error() != "processing: enc: 40%" {
		t.Fatalf("err %v", err)
	}
	var sl mediafiles.Slot
	_ = database.Get(context.Background(), w.s.Read(), "slots", w.slotID, &sl)
	if sl.State != mediafiles.SlotDownloading {
		t.Fatalf("slot %s", sl.State)
	}
	if entries, _ := os.ReadDir(w.lib); len(entries) != 0 {
		t.Fatal("placed while waiting")
	}
}

// The replacement is moved into the Library; the download is not touched.
func TestImportUsesReplacement(t *testing.T) {
	w := setup(t)
	out := mediaTemp(t)
	replacementFile := filepath.Join(out, relName+".mkv")
	write(t, replacementFile, 512)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %+v err %v", imp, err)
	}
	files, _ := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "")
	if len(files) != 1 || files[0].Size != 512 {
		t.Fatalf("files %+v", files)
	}
	if fi, err := os.Stat(filepath.Join(w.dl, relName+".mkv")); err != nil || fi.Size() != 2048 {
		t.Fatalf("the download changed: %v", err)
	}
	if exists(replacementFile) {
		t.Fatal("the plugin's file was left behind")
	}
	var d domain.Download
	_ = database.Get(context.Background(), w.s.Read(), "downloads", w.dlID, &d)
	if d.SavePath != w.dl {
		t.Fatalf("the stored download now names %q", d.SavePath)
	}
}

// A season or album import reads the download row again: the replacement
// must survive that.
func TestAlbumImportUsesReplacement(t *testing.T) {
	defer func(old bool) { canImportAlbums = old }(canImportAlbums)
	canImportAlbums = true
	names := []string{"01 - Dawn.flac", "02 - Glass River.flac", "03 - Night Train.flac"}
	w := albumSetup(t, 1, names...)
	out := mediaTemp(t)
	for _, n := range names {
		write(t, filepath.Join(out, n), 4096)
	}
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}}
	if _, err := im.Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		fi, err := os.Stat(filepath.Join(w.lib, "Lab Band", "First Light (2020)", n))
		if err != nil || fi.Size() != 4096 {
			t.Fatalf("%s: not the replacement (%v)", n, err)
		}
	}
}

// A replacement may be far smaller than its Release claimed.
func TestClaimCheckSkipsReplacement(t *testing.T) {
	cands := []Candidate{{Path: "a.mkv", Size: 1 << 20}}
	fr := fakeRules{on: true, floors: true}
	if fr.claimMismatch(1<<30, cands) == "" {
		t.Fatal("a tiny original must be refused")
	}
	fr.replaced = true
	if why := fr.claimMismatch(1<<30, cands); why != "" {
		t.Fatal(why)
	}
}

// The import Job asks again as the same try until the plugin is done, and
// says which plugins it was waiting for.
func TestImportJobRunsAgainUntilReplaced(t *testing.T) {
	defer func(old time.Duration) { recheckEvery = old }(recheckEvery)
	recheckEvery = 20 * time.Millisecond
	w := setup(t)
	out := mediaTemp(t)
	write(t, filepath.Join(out, relName+".mkv"), 512)
	var asked [][]string
	im := &Importer{Store: w.s}
	im.Check = func(_ context.Context, a CheckAsk) CheckAnswer {
		asked = append(asked, a.Waiting)
		if len(asked) < 4 {
			return CheckAnswer{Answer: CheckWait, Waiting: []string{"enc"}, Reason: "encoding"}
		}
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}
	q := jobs.New(w.s, jobs.Options{Workers: 1, MaxAttempts: 2, PollInterval: 10 * time.Millisecond})
	q.Handle(KindImport, im.HandleJob)
	ctx := context.Background()
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	id, _, err := q.Enqueue(ctx, KindImport, &domain.Subject{Type: "download", ID: w.dlID}, nil, "", domain.System)
	if err != nil {
		t.Fatal(err)
	}
	var j jobs.Job
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if err := database.Get(ctx, w.s.Read(), "jobs", id, &j); err != nil {
			t.Fatal(err)
		}
		if j.State == "done" || j.State == "failed" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("job still %s", j.State)
		}
	}
	if j.State != "done" || j.Attempt != 1 || len(asked) != 4 {
		t.Fatalf("job %s, try %d, asked %d times", j.State, j.Attempt, len(asked))
	}
	if len(asked[0]) != 0 || len(asked[3]) != 1 || asked[3][0] != "enc" {
		t.Fatalf("waiting %v", asked)
	}
}

// A season pack taken for one episode hands a plugin that episode and its
// side files, not the rest of the season.
func TestPluginIsGivenOnlyWhatWouldImport(t *testing.T) {
	var files []string
	for _, e := range []string{"E01", "E02", "E03"} {
		stem := "Copper.Valley.S01" + e + ".1080p.WEB.x264-GRP"
		files = append(files, stem+".mkv", stem+".en.srt")
	}
	w := showSetup(t, []int{2}, files...)
	if _, err := SaveSideFiles(context.Background(), w.s, SideFiles{On: true, Types: []string{"srt"}}, domain.System); err != nil {
		t.Fatal(err)
	}
	var got []string
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		got = nil
		for _, f := range a.Import {
			got = append(got, filepath.Base(f))
		}
		return CheckAnswer{Answer: CheckWait}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	want := []string{"Copper.Valley.S01E02.1080p.WEB.x264-GRP.mkv", "Copper.Valley.S01E02.1080p.WEB.x264-GRP.en.srt"}
	if !slices.Equal(got, want) {
		t.Fatalf("given %v", got)
	}
}

// When part of what was wanted would not import, there is nothing to work on.
func TestPluginIsGivenNothingWhenAWantedFileIsMissing(t *testing.T) {
	w := showSetup(t, []int{2, 3}, "Copper.Valley.S01E02.1080p.WEB.x264-GRP.mkv")
	asked := false
	im := &Importer{Store: w.s, Check: func(_ context.Context, a CheckAsk) CheckAnswer {
		asked = true
		if a.Import == nil || len(a.Import) != 0 {
			t.Errorf("given %v", a.Import)
		}
		return CheckAnswer{Answer: CheckWait}
	}}
	_, _ = im.Import(context.Background(), w.dlID, false, domain.System)
	if !asked {
		t.Fatal("not asked")
	}
}

// Files handed back that would not import leave the originals to be imported,
// and the Release is not turned down for them.
func TestBadReplacementImportsOriginals(t *testing.T) {
	for name, hand := range map[string]func(t *testing.T, out string){
		"empty folder": func(*testing.T, string) {},
		"wrong episode": func(t *testing.T, out string) {
			write(t, filepath.Join(out, "Copper.Valley.S01E01.1080p.WEB.H.265-GRP.mkv"), 512)
		},
		"empty file": func(t *testing.T, out string) {
			write(t, filepath.Join(out, "Copper.Valley.S01E02.1080p.WEB.H.265-GRP.mkv"), 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{2}, "Copper.Valley.S01E02.1080p.WEB.x264-GRP.mkv")
			out := mediaTemp(t)
			hand(t, out)
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
				return CheckAnswer{Answer: CheckReplace, Dir: out}
			}}
			imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
			if err != nil || imp.State != "done" {
				t.Fatalf("import %+v err %v", imp, err)
			}
			placed, _ := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "")
			if len(placed) != 1 || placed[0].Size != 2048 {
				t.Fatalf("not the original: %+v", placed)
			}
		})
	}
}

// A pack's one wanted episode, renamed for its new codec, is enough to hand back.
func TestPartialPackReplacementImports(t *testing.T) {
	w := showSetup(t, []int{2}, "Copper.Valley.S01E01.1080p.WEB.x264-GRP.mkv", "Copper.Valley.S01E02.1080p.WEB.x264-GRP.mkv")
	out := mediaTemp(t)
	write(t, filepath.Join(out, "Copper.Valley.S01E02.1080p.WEB.H.265-GRP.mkv"), 512)
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		return CheckAnswer{Answer: CheckReplace, Dir: out}
	}}
	imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("import %+v err %v", imp, err)
	}
	placed, _ := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "")
	if len(placed) != 1 || placed[0].Size != 512 {
		t.Fatalf("not the replacement: %+v", placed)
	}
}

// When the wait runs out, a download a plugin must check waits in Review;
// any other is imported.
func TestWaitRunsOut(t *testing.T) {
	for name, c := range map[string]struct {
		hold  bool
		state string
	}{"must check": {true, "held"}, "optional": {false, "done"}} {
		t.Run(name, func(t *testing.T) {
			w := setup(t)
			im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
				return CheckAnswer{Answer: CheckWait, Waiting: []string{"enc"}, Hold: c.hold}
			}}
			ctx := withWaiting(context.Background(), []string{"enc"}, true, nil)
			imp, err := im.Import(ctx, w.dlID, false, domain.System)
			if err != nil || imp.State != c.state {
				t.Fatalf("import %+v err %v", imp, err)
			}
		})
	}
}

// A check cut short by the app stopping places nothing: the Slot waits for
// the next start, where it is checked again.
func TestStoppedCheckPlacesNothing(t *testing.T) {
	w := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	im := &Importer{Store: w.s, Check: func(context.Context, CheckAsk) CheckAnswer {
		cancel()
		return CheckAnswer{Answer: CheckPass}
	}}
	if _, err := im.Import(ctx, w.dlID, false, domain.System); err == nil {
		t.Fatal("imported after the check was cut short")
	}
	placed, _ := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "")
	if len(placed) != 0 {
		t.Fatalf("placed %+v", placed)
	}
}

// A video no episode fits keeps its download, also when a plugin hands back
// only the files HolyArrs would import.
func TestReplacementKeepsTheExtraVideo(t *testing.T) {
	for name, c := range map[string]struct {
		give func(CheckAsk) []string
		ext  string
	}{
		"what would be imported": {func(a CheckAsk) []string { return a.Import }, ".mkv"},
		"every video":            {func(a CheckAsk) []string { return a.Files }, ".mkv"},
		"every video, converted": {func(a CheckAsk) []string { return a.Files }, ".mp4"},
	} {
		t.Run(name, func(t *testing.T) {
			w := showSetup(t, []int{1, 2}, "Copper.Valley.S01E01.mkv", "Copper.Valley.S01E02.mkv", "Copper.Valley.S01E05.mkv")
			out := mediaTemp(t)
			im := &Importer{Store: w.s, Check: func(_ context.Context, ask CheckAsk) CheckAnswer {
				for _, f := range c.give(ask) {
					write(t, filepath.Join(out, strings.TrimSuffix(filepath.Base(f), ".mkv")+c.ext), 512)
				}
				return CheckAnswer{Answer: CheckReplace, Dir: out}
			}}
			imp, err := im.Import(context.Background(), w.dlID, false, domain.System)
			if err != nil || imp.State != "partly_done" {
				t.Fatalf("import %+v err %v", imp, err)
			}
			placed, _ := database.Select[mediafiles.File](context.Background(), w.s.Read(), "files", "")
			if len(placed) != 2 || placed[0].Size != 512 || placed[1].Size != 512 {
				t.Fatalf("not the plugin's files: %+v", placed)
			}
			left, err := mediafiles.UnmatchedWaiting(context.Background(), w.s.Read(), []int64{w.dlID})
			if err != nil || !slices.Equal(left[w.dlID], []string{"Copper.Valley.S01E05.mkv"}) {
				t.Fatalf("still waiting: %v %v", left, err)
			}
			// It is the download's own file: placing that by hand ends the wait.
			for _, st := range imp.Plan {
				if st.Unmatched && !strings.HasPrefix(st.SourceFile, w.dl) {
					t.Fatalf("waits for %s, not for the download's file", st.SourceFile)
				}
			}
			extra := filepath.Join(w.dl, packName, "Copper.Valley.S01E05.mkv")
			rs, err := im.ImportByHand(context.Background(), []ByHandItem{{Path: extra, SlotID: w.slots[3]}}, domain.System)
			if err != nil || rs[0].Outcome != "placed" {
				t.Fatalf("by hand %+v %v", rs, err)
			}
			if left, err := mediafiles.UnmatchedWaiting(context.Background(), w.s.Read(), []int64{w.dlID}); err != nil || len(left) != 0 {
				t.Fatalf("placed by hand and still waiting: %v %v", left, err)
			}
		})
	}
}
