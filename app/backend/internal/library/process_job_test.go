package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The fake reader knows a video by what the test wrote in it.
var processInfos = map[string]mediafiles.Info{
	"original": pInfo(2*time.Hour, pVideo(), pAudio("eng", true), pAudio("fre", false), pAudio("ger", false)),
	"good":     pInfo(2*time.Hour, pVideo(), pAudio("eng", false), pAudio("fre", true)),
	"short":    pInfo(time.Hour, pVideo(), pAudio("eng", false), pAudio("fre", true)),
}

func fakeInspect(path string) (mediafiles.Info, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return mediafiles.Info{}, err
	}
	if i, ok := processInfos[string(b)]; ok {
		return i, nil
	}
	return mediafiles.Info{}, mediafiles.ErrUnsupported
}

type processWorld struct {
	p    *Processor
	s    *database.Store
	lf   mediafiles.LibraryFolder
	file mediafiles.File
	live string
	asks atomic.Int32
}

// newProcessWorld is a movie with one imported file whose folder keeps
// French and English and makes French the default.
func newProcessWorld(t *testing.T, answer func(ask ProcessAsk) (ProcessMade, error)) *processWorld {
	t.Helper()
	t.Setenv("HOLYARRS_FLAGS", "process_files")
	ctx := context.Background()
	_, s, lf, id := renameWorld(t)
	lf, err := UpdateFolder(ctx, s, lf.ID, FolderChange{NewTitleAudio: &[]string{"fr", "en"},
		Process: &mediafiles.ProcessRecipe{DefaultAudio: "fr", KeepAudio: true}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if lf.Process.DefaultAudio != "fr" || !lf.Process.KeepAudio {
		t.Fatalf("recipe not saved: %+v", lf.Process)
	}
	w := &processWorld{s: s, lf: lf}
	w.file = putFile(t, s, lf, id, "Dune - Part Two (2024)/Dune - Part Two (2024).mkv", "Dune.Part.Two.2024.1080p.BluRay-HOLYARRS", "imported")
	w.live = filepath.Join(lf.Path, filepath.FromSlash(w.file.RelativePath))
	writeFile(t, w.live, "original")
	w.p = &Processor{Store: s, Inspect: fakeInspect, On: func() bool { return true }, Now: func() time.Time { return now },
		Call: func(ctx context.Context, ask ProcessAsk) (ProcessMade, error) {
			w.asks.Add(1)
			return answer(ask)
		}}
	return w
}

// writes makes a plugin that writes body as name in the work folder.
func writes(name, body string) func(ask ProcessAsk) (ProcessMade, error) {
	return func(ask ProcessAsk) (ProcessMade, error) {
		if err := os.WriteFile(filepath.Join(ask.Work, name), []byte(body), 0o644); err != nil {
			return ProcessMade{}, err
		}
		return ProcessMade{Plugin: "remux", Name: name}, nil
	}
}

func bodyOf(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func processedRow(t *testing.T, s *database.Store, fileID int64) (state, reason string) {
	t.Helper()
	err := s.Read().QueryRowContext(context.Background(), "SELECT state, reason FROM processed_files WHERE file_id = ?", fileID).Scan(&state, &reason)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	return state, reason
}

func eventsOf(t *testing.T, s *database.Store, kind string) []domain.Event {
	t.Helper()
	es, _, err := s.Events(context.Background(), database.EventFilter{Kinds: []string{kind}})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func TestProcessSwapsInTheCheckedFile(t *testing.T) {
	var asked ProcessAsk
	w := newProcessWorld(t, func(ask ProcessAsk) (ProcessMade, error) {
		asked = ask
		return writes("new.mkv", "good")(ask)
	})
	ctx := context.Background()
	res, err := w.p.Process(ctx, w.file.ID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if asked.Audio.Default != 1 || fmt.Sprint(asked.Audio.Keep) != "[0 1]" || fmt.Sprint(asked.Languages) != "[en fr de]" {
		t.Fatalf("the plugin was asked %+v", asked)
	}
	if got := bodyOf(t, w.live); got != "good" {
		t.Fatalf("the Library holds %q, want the new file", got)
	}
	if !strings.HasPrefix(res.Held, ".holyarrs-replaced/") || bodyOf(t, filepath.Join(w.lf.Path, res.Held)) != "original" {
		t.Fatalf("the original is not in the holding folder: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(w.lf.Path, importer.ProcessingDir, fmt.Sprint(w.file.ID))); !os.IsNotExist(err) {
		t.Fatalf("the work folder is left behind: %v", err)
	}
	// The live row keeps its id, release name and quality; the original shows in Recently deleted.
	f := fileRow(t, w.s, w.file.ID)
	if f.State != "present" || *f.ReleaseName != *w.file.ReleaseName || f.MediaInfo["processed_by"] != "remux" || f.Size != int64(len("good")) {
		t.Fatalf("live row %+v", f)
	}
	held, err := mediafiles.HeldPathsIn(ctx, w.s.Read(), w.lf.ID, ".holyarrs-replaced/")
	if err != nil || len(held) != 1 || held[0] != res.Held {
		t.Fatalf("Recently deleted lists %v (%v), want %s", held, err, res.Held)
	}
	if state, _ := processedRow(t, w.s, w.file.ID); state != "done" {
		t.Fatalf("processed state %q", state)
	}
	if es := eventsOf(t, w.s, EventProcessed); len(es) != 1 || es[0].Data["plugin"] != "remux" {
		t.Fatalf("History %+v", es)
	}
	// A second run changes nothing.
	if res, err := w.p.Process(ctx, w.file.ID, domain.System); err != nil || res.Skipped == "" || w.asks.Load() != 1 {
		t.Fatalf("second run %+v %v, asks %d", res, err, w.asks.Load())
	}
}

func TestProcessKeepsTheOriginalWhenTheCheckFails(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "short"))
	_, err := w.p.Process(context.Background(), w.file.ID, domain.System)
	if err == nil || !strings.Contains(err.Error(), "long") {
		t.Fatalf("a file an hour short must be refused, got %v", err)
	}
	if got := bodyOf(t, w.live); got != "original" {
		t.Fatalf("the original was touched: %q", got)
	}
	if f := fileRow(t, w.s, w.file.ID); f.MediaInfo["processed_by"] != nil {
		t.Fatalf("the row changed: %+v", f)
	}
}

func TestProcessRefusesAFileOutsideTheWorkFolder(t *testing.T) {
	w := newProcessWorld(t, func(ask ProcessAsk) (ProcessMade, error) {
		outside := filepath.Join(filepath.Dir(ask.File), "elsewhere.mkv")
		if err := os.WriteFile(outside, []byte("good"), 0o644); err != nil {
			return ProcessMade{}, err
		}
		if err := os.Symlink(outside, filepath.Join(ask.Work, "new.mkv")); err != nil {
			return ProcessMade{}, err
		}
		return ProcessMade{Plugin: "remux", Name: "new.mkv"}, nil
	})
	if _, err := w.p.Process(context.Background(), w.file.ID, domain.System); err == nil {
		t.Fatal("a link out of the work folder must be refused")
	}
	if got := bodyOf(t, w.live); got != "original" {
		t.Fatalf("the original was touched: %q", got)
	}
}

func TestProcessSkipsWhenNothingChanges(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "good"))
	writeFile(t, w.live, "good") // already French by default, no German
	res, err := w.p.Process(context.Background(), w.file.ID, domain.System)
	if err != nil || res.Skipped == "" || w.asks.Load() != 0 {
		t.Fatalf("%+v %v, asks %d", res, err, w.asks.Load())
	}
}

func TestProcessJobFailureIsRecordedAndFinal(t *testing.T) {
	w := newProcessWorld(t, func(ProcessAsk) (ProcessMade, error) {
		return ProcessMade{Plugin: "remux"}, errors.New("ffmpeg exited with 1")
	})
	ended := make(chan int64, 4)
	w.p.AfterProcess = func(_ context.Context, id int64) { ended <- id }
	processQueue(t, w)
	if err := w.p.Queue(context.Background(), w.file.ID); err != nil {
		t.Fatal(err)
	}
	waitEnded(t, ended, w.file.ID)
	if state, reason := processedRow(t, w.s, w.file.ID); state != "failed" || !strings.Contains(reason, "ffmpeg") {
		t.Fatalf("processed %q %q", state, reason)
	}
	if es := eventsOf(t, w.s, EventProcessFailed); len(es) != 1 || !strings.Contains(es[0].Summary, "remux") {
		t.Fatalf("History %+v", es)
	}
	if w.asks.Load() != 1 {
		t.Fatalf("a failed change is not tried again on its own: %d asks", w.asks.Load())
	}
}

func TestProcessJobWaitsForAStoppedPlugin(t *testing.T) {
	var gone atomic.Bool
	gone.Store(true)
	w := newProcessWorld(t, func(ask ProcessAsk) (ProcessMade, error) {
		if gone.Load() {
			return ProcessMade{}, fmt.Errorf("%w (stopped)", ErrProcessorGone)
		}
		return writes("new.mkv", "good")(ask)
	})
	old := processRetryEvery
	processRetryEvery = 20 * time.Millisecond
	t.Cleanup(func() { processRetryEvery = old })
	w.p.Now = nil // the retry is timed on the real clock
	ended := make(chan int64, 4)
	w.p.AfterProcess = func(_ context.Context, id int64) { ended <- id }
	processQueue(t, w)
	if err := w.p.Queue(context.Background(), w.file.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for w.asks.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if w.asks.Load() < 2 {
		t.Fatal("the plugin was not asked again")
	}
	gone.Store(false)
	waitEnded(t, ended, w.file.ID)
	if got := bodyOf(t, w.live); got != "good" {
		t.Fatalf("once back, the plugin's file is swapped in; the Library holds %q", got)
	}
}

func TestProcessHoldsTheImportUntilTheChangeEnds(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "good"))
	slotID := w.file.SlotIDs[0]
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", w.file.ID, slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e := domain.Event{Kind: "import_done", Data: map[string]any{"placed_slot_ids": []any{float64(slotID)}}}
	got := make(chan domain.Event, 1)
	if !w.p.Hold(e, func(e domain.Event) { got <- e }) {
		t.Fatal("an import whose file waits for a change is held")
	}
	select {
	case <-got:
		t.Fatal("given before the change ended")
	case <-time.After(20 * time.Millisecond):
	}
	if _, err := w.p.Process(context.Background(), w.file.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	w.p.ended(context.Background(), w.file.ID)
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("not given once the change ended")
	}
	if w.p.Hold(e, func(domain.Event) {}) {
		t.Fatal("a file already changed holds nothing")
	}
}

func processQueue(t *testing.T, w *processWorld) *jobs.Queue {
	t.Helper()
	q := jobs.New(w.s, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond, BaseBackoff: 10 * time.Millisecond})
	w.p.Register(q)
	if err := q.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	return q
}

func waitEnded(t *testing.T, ended chan int64, want int64) {
	t.Helper()
	select {
	case id := <-ended:
		if id != want {
			t.Fatalf("ended %d, want %d", id, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the change Job did not end")
	}
}

func TestProcessRecipeIsNotSavedWhileTheSwitchIsOff(t *testing.T) {
	t.Setenv("HOLYARRS_FLAGS", "")
	_, s, lf, _ := renameWorld(t)
	lf, err := UpdateFolder(context.Background(), s, lf.ID, FolderChange{Process: &mediafiles.ProcessRecipe{DefaultAudio: "fr"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if !lf.Process.Empty() {
		t.Fatalf("a recipe was saved with the switch off: %+v", lf.Process)
	}
}
