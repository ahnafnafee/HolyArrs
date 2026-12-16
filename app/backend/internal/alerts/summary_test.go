package alerts

import (
	"context"
	"net/url"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The daily summary goes once a day, from 8 in the morning, and only when
// something came in or failed (#1557).
func TestDailySummary(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	base, got := fakeApp(t, func(int) (int, string) { return 200, `{"status":1}` })
	t.Setenv("HOLYARRS_PUSHOVER_URL", base)
	if _, err := Add(ctx, s, v, Input{Name: "Push", Kind: "pushover", UserKey: pushUser, AppToken: pushToken, AllowLocal: &yes, Moments: []string{MomentSummary}}, domain.System); err != nil {
		t.Fatal(err)
	}
	morning := time.Date(2026, 3, 10, 8, 5, 0, 0, time.UTC)
	for _, e := range []domain.Event{
		{Kind: "import_done", Summary: "Dune", At: morning.Add(-3 * time.Hour)},
		{Kind: "import_done", Summary: "Dune", At: morning.Add(-2 * time.Hour)},
		{Kind: "download_failed", Summary: "Heat", At: morning.Add(-time.Hour)},
		{Kind: "import_done", Summary: "Old", At: morning.Add(-30 * time.Hour)},
	} {
		if err := s.AddEvent(ctx, &e); err != nil {
			t.Fatal(err)
		}
	}
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{}}
	// Too early, then due, then already sent, then a quiet next day.
	for _, now := range []time.Time{morning.Add(-time.Hour), morning, morning.Add(time.Hour), morning.Add(24 * time.Hour)} {
		if err := snd.Summary(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	calls := got()
	if len(calls) != 1 {
		t.Fatalf("sent %d times", len(calls))
	}
	f, err := url.ParseQuery(calls[0].body)
	if err != nil {
		t.Fatal(err)
	}
	if title, text := f.Get("title"), f.Get("message"); title != "Daily summary: 1 in, 1 failed" || text != "Came in:\nDune ×2\n\nFailed:\nHeat" {
		t.Fatalf("title %q text %q", title, text)
	}
}
