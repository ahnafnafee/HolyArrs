package downloads

import (
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func TestFirstBackIsTheEarliestRestingDownloader(t *testing.T) {
	now := time.Now()
	soon, later, past := now.Add(5*time.Minute), now.Add(30*time.Minute), now.Add(-time.Minute)
	list := []domain.Downloader{{Name: "a", BackoffUntil: &later}, {Name: "b", BackoffUntil: &soon}, {Name: "c", BackoffUntil: &past}, {Name: "d"}}
	if got := firstBack(list, now); !got.Equal(soon) {
		t.Fatalf("firstBack = %s, want %s", got, soon)
	}
	if got := firstBack([]domain.Downloader{{Name: "d"}, {Name: "c", BackoffUntil: &past}}, now); !got.IsZero() {
		t.Fatalf("no Downloader resting: firstBack = %s, want zero", got)
	}
	var re interface{ RetryAt() time.Time } = &RestingError{Msg: "x", Until: soon}
	if !re.RetryAt().Equal(soon) {
		t.Fatal("RestingError.RetryAt")
	}
}
