package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Without a plugin that changes files, an import in a recipe folder is not
// held for 15 minutes and no Job is queued or tried every minute for a day.
func TestProcessWithoutAPluginHoldsAndAsksNothing(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "good"))
	w.p.Installed = func() bool { return false }
	slotID := w.file.SlotIDs[0]
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET file_id = ? WHERE id = ?", w.file.ID, slotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e := domain.Event{Kind: "import_done", Data: map[string]any{"placed_slot_ids": []any{float64(slotID)}}}
	if w.p.Hold(e, func(domain.Event) {}) {
		t.Fatal("an import was held with no plugin to change it")
	}
	q := processQueue(t, w)
	w.p.OnEvent(e)
	time.Sleep(50 * time.Millisecond)
	var n int
	if err := w.s.Read().QueryRow("SELECT COUNT(*) FROM jobs WHERE kind = ?", KindProcess).Scan(&n); err != nil {
		t.Fatal(err)
	}
	_ = q
	if n != 0 {
		t.Fatalf("%d change Jobs queued with no plugin", n)
	}
	res, err := w.p.Process(context.Background(), w.file.ID, domain.System)
	if err != nil || res.Skipped == "" || w.asks.Load() != 0 {
		t.Fatalf("Process without a plugin: %+v %v, asked %d", res, err, w.asks.Load())
	}
	if got := bodyOf(t, w.live); got != "original" {
		t.Fatalf("the Library holds %q", got)
	}
}

// A disk without room for the copy beside the original never asks the
// plugin: the Job waits and tries again, and the original stays.
func TestProcessWaitsWhenTheDiskHasNoRoom(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "good"))
	old := checkSpace
	checkSpace = func(string, int64) error { return errors.New("only 10 MB free") }
	t.Cleanup(func() { checkSpace = old })
	_, err := w.p.Process(context.Background(), w.file.ID, domain.System)
	if !errors.Is(err, errNoRoom) {
		t.Fatalf("err %v, want errNoRoom", err)
	}
	if w.asks.Load() != 0 || bodyOf(t, w.live) != "original" {
		t.Fatalf("asked %d, Library %q", w.asks.Load(), bodyOf(t, w.live))
	}
	if state, _ := processedRow(t, w.s, w.file.ID); state != "" {
		t.Fatalf("a full disk was recorded as %q; it must wait, not fail", state)
	}
}

// A stopped plugin is asked again after 1, 2, 4 ... minutes, at most every
// half hour, so a day of waiting is about 55 Jobs, not 1,440.
func TestProcessWaitBacksOff(t *testing.T) {
	w := newProcessWorld(t, func(ProcessAsk) (ProcessMade, error) { return ProcessMade{}, ErrProcessorGone })
	old := processRetryEvery
	processRetryEvery = 10 * time.Millisecond
	t.Cleanup(func() { processRetryEvery = old })
	w.p.Now = nil
	processQueue(t, w)
	if err := w.p.Queue(context.Background(), w.file.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for w.asks.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	rows, err := w.s.Read().Query("SELECT json_extract(params, '$.wait_every_ms') FROM jobs WHERE kind = ? AND json_extract(params, '$.wait_every_ms') IS NOT NULL ORDER BY id", KindProcess)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []float64
	for rows.Next() {
		var f float64
		if err := rows.Scan(&f); err != nil {
			t.Fatal(err)
		}
		got = append(got, f)
	}
	if len(got) < 3 || got[1] != 2*got[0] || got[2] != 2*got[1] {
		t.Fatalf("waits between tries %v, want each twice the last", got)
	}
	every, total, tries := time.Minute, time.Duration(0), 0
	for total < processWaitLimit {
		total, tries, every = total+every, tries+1, min(2*every, processRetryMax)
	}
	if tries > 60 {
		t.Fatalf("%d tries in a day", tries)
	}
}

// A torrent that still seeds from a hard link of the imported file keeps
// its bytes: the swap gives the Library path a new file and leaves the
// seeded one alone (Tdarr's known way to break seeds).
func TestProcessLeavesASeedingLinkAlone(t *testing.T) {
	w := newProcessWorld(t, writes("new.mkv", "good"))
	seed := filepath.Join(t.TempDir(), "seed.mkv")
	if err := os.Link(w.live, seed); err != nil {
		t.Skip("no hard links here:", err)
	}
	if _, err := w.p.Process(context.Background(), w.file.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	if bodyOf(t, seed) != "original" || bodyOf(t, w.live) != "good" {
		t.Fatalf("seed %q, Library %q", bodyOf(t, seed), bodyOf(t, w.live))
	}
}

// Odd track lists: nothing tagged, the default language missing, and a
// language the folder does not keep as the only one.
func TestPlanAudioOddFiles(t *testing.T) {
	r := mediafiles.ProcessRecipe{DefaultAudio: "fr", KeepAudio: true}
	langs := []string{"fr", "en"}
	untagged := mediafiles.Track{Kind: "audio", Untagged: true}
	cases := []struct {
		name   string
		tracks []mediafiles.Track
		keep   string
		def    int
		change bool
	}{
		{"no audio", []mediafiles.Track{pVideo()}, "[]", -1, false},
		{"all untagged", []mediafiles.Track{pVideo(), untagged, untagged}, "[0 1]", -1, false},
		{"no french", []mediafiles.Track{pVideo(), pAudio("eng", true), pAudio("ger", false)}, "[0]", -1, true},
		{"only german", []mediafiles.Track{pVideo(), pAudio("ger", true)}, "[0]", -1, false},
		{"french already default", []mediafiles.Track{pVideo(), pAudio("fre", true), pAudio("eng", false)}, "[0 1]", 0, false},
	}
	for _, c := range cases {
		p, ch := planAudio(c.tracks, r, langs)
		if fmt.Sprint(p.Keep) != c.keep || p.Default != c.def || ch != c.change {
			t.Errorf("%s: keep %v default %d change %v", c.name, p.Keep, p.Default, ch)
		}
	}
	if _, err := folderRecipe("music", r); err == nil {
		t.Error("a music folder took a recipe")
	}
}
