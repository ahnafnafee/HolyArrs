package downloads

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A paused Downloader waits on a person, so its old rest sets no time.
func TestFirstBackSkipsAPausedDownloader(t *testing.T) {
	now := time.Now()
	later := now.Add(5 * time.Minute)
	if got := firstBack([]domain.Downloader{{Name: "p", State: "disabled", BackoffUntil: &later}}, now); !got.IsZero() {
		t.Fatalf("firstBack = %s, want zero", got)
	}
}

// A send nobody answers starts a rest, and the grab waits for that rest with
// its Slot still chosen.
func TestSendThatGetsNoAnswerWaitsForTheRest(t *testing.T) {
	w, m := setup(t)
	w.exec(t, "UPDATE downloaders SET url = 'http://127.0.0.1:1'")
	err := m.HandleGrab(context.Background(), grabRun(w, 1))
	var re *RestingError
	if !errors.As(err, &re) || !re.Until.After(w.now()) {
		t.Fatalf("error %v, want a rest to wait for", err)
	}
	if s := w.slot(t); s.State != "chosen" {
		t.Fatalf("slot is %s, want chosen", s.State)
	}
}

// A Downloader that answers and says no is not a wait: the Release is
// turned down at once, so the next search takes another one.
func TestRefusedSendIsNotAWait(t *testing.T) {
	w, m := setup(t)
	w.fake.addFails = true
	if err := m.HandleGrab(context.Background(), grabRun(w, 1)); err != nil {
		t.Fatalf("error %v, want the refusal handled", err)
	}
	if r := w.release(t); r.State != "turned_down" {
		t.Fatalf("release is %s, want turned_down", r.State)
	}
	if s := w.slot(t); s.State == "chosen" {
		t.Fatal("slot still chosen")
	}
}
