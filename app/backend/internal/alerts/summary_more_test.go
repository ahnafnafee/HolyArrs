package alerts

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// With no Alert ticking the summary nothing is stamped, so ticking it later
// the same morning still sends; a long list stops at 20 names and says how
// many more; the day follows the server's own time zone.
func TestDailySummaryLateTickAndLongList(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	base, got := fakeApp(t, func(int) (int, string) { return 200, `{"status":1}` })
	t.Setenv("HOLYARRS_PUSHOVER_URL", base)
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	morning := time.Date(2026, 3, 10, 8, 5, 0, 0, ny)
	for i := range 25 {
		e := domain.Event{Kind: "import_done", Summary: fmt.Sprintf("Title %02d", i), At: morning.Add(-time.Duration(i+1) * time.Minute)}
		if err := s.AddEvent(ctx, &e); err != nil {
			t.Fatal(err)
		}
	}
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{}}
	if err := snd.Summary(ctx, morning); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, s, v, Input{Name: "Push", Kind: "pushover", UserKey: pushUser, AppToken: pushToken, AllowLocal: &yes, Moments: []string{MomentSummary}}, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := snd.Summary(ctx, morning.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	calls := got()
	if len(calls) != 1 {
		t.Fatalf("sent %d times", len(calls))
	}
	f, _ := url.ParseQuery(calls[0].body)
	lines := strings.Split(f.Get("message"), "\n")
	if f.Get("title") != "Daily summary: 25 in, 0 failed" || len(lines) != 22 || lines[21] != "+ 5" {
		t.Fatalf("title %q lines %d last %q", f.Get("title"), len(lines), lines[len(lines)-1])
	}
}
