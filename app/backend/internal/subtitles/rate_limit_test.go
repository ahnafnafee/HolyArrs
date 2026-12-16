package subtitles

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
)

// While the only site is rate-limited a File is not recorded as searched with
// no result: it waits for the window to end.
func TestSearch_RateLimitedSiteLeavesTheWishAlone(t *testing.T) {
	f := newFix(t)
	t.Setenv("HOLYARRS_FLAGS", startup.Lab)
	site := &fakesite.Site{} // nothing to offer
	srv := httptest.NewServer(site)
	defer srv.Close()
	ctx := context.Background()
	if _, err := AddSite(ctx, f.st, nil, SiteInput{Kind: "fake", URL: srv.URL, AllowLocalNetwork: true,
		Limits: &SiteLimits{GapMS: 1, PerWindow: 1, WindowSeconds: 3600}}, domain.System); err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: f.st}
	wishAll(t, f, Want{Language: "ja"})

	wish := func() (state string, tries int, next sql.NullString) {
		t.Helper()
		if err := f.st.Read().QueryRow("SELECT state, tries, next_try_at FROM subtitles WHERE file_id = ? AND place = 'wish'", f.movieFile).
			Scan(&state, &tries, &next); err != nil {
			t.Fatal(err)
		}
		return
	}
	search := func() Outcome {
		t.Helper()
		res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
		if err != nil || len(res.Outcomes) != 1 {
			t.Fatalf("%+v %v", res, err)
		}
		return res.Outcomes[0]
	}

	if o := search(); o.Result != "none_good_enough" {
		t.Fatalf("first search: %+v", o)
	}
	// The window is used up: once as the call is refused, once while the site rests.
	for _, when := range []string{"refused", "resting"} {
		o := search()
		state, tries, next := wish()
		if o.Result != "waiting" || tries != 1 || state != "none_good_enough" {
			t.Fatalf("%s: result %s, state %s, tries %d", when, o.Result, state, tries)
		}
		at, err := time.Parse(time.RFC3339, next.String)
		if d := time.Until(at); err != nil || d <= 0 || d > time.Hour+time.Minute {
			t.Fatalf("%s: retry in %v (%q %v), want when the window ends", when, d, next.String, err)
		}
	}
	if site.Searches != 1 {
		t.Fatalf("%d calls", site.Searches)
	}
	if n := len(eventsOf(t, f.st, EventNoneGood)); n != 1 {
		t.Fatalf("%d none good events", n)
	}
}

// A passing subtitle the site will not hand out today is not "none good
// enough": the File waits until the day's downloads reset.
func TestSearch_UsedUpDownloadsLeaveTheWishAlone(t *testing.T) {
	f := newFix(t)
	s, _ := svc(t, f, fakesite.Lab())
	ctx := context.Background()
	wishAll(t, f, Want{Language: "en"})
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE subtitle_sites SET limits = json_set(limits, '$.downloads_per_day', 1), downloads_today = 1, downloads_reset_at = ?",
			database.FormatTime(time.Now().Add(5*time.Hour)))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	if err != nil || len(res.Outcomes) != 1 || res.Outcomes[0].Result != "waiting" {
		t.Fatalf("%+v %v", res.Outcomes, err)
	}
	var tries int
	var next sql.NullString
	if err := f.st.Read().QueryRow("SELECT tries, next_try_at FROM subtitles WHERE file_id = ? AND place = 'wish'", f.movieFile).Scan(&tries, &next); err != nil || tries != 0 || !next.Valid {
		t.Fatalf("tries %d, next %v, %v", tries, next, err)
	}
}

// A site that is down, not at its limit, does not hold a title once another
// site was searched and found nothing: that search counts. With no other site
// the title waits for the down one.
func TestSearch_DownSiteHoldsOnlyWhenNothingWasSearched(t *testing.T) {
	f := newFix(t)
	s, _ := svc(t, f, &fakesite.Site{}) // answers, has nothing
	ctx := context.Background()
	wishAll(t, f, Want{Language: "ja"})
	down := &fakesite.Site{Fail: 503}
	srv := httptest.NewServer(down)
	defer srv.Close()
	if _, err := AddSite(ctx, f.st, nil, SiteInput{Kind: "fake", Name: "down", URL: srv.URL, AllowLocalNetwork: true,
		Limits: &SiteLimits{GapMS: 1, PerWindow: 1000, WindowSeconds: 3600}}, domain.System); err != nil {
		t.Fatal(err)
	}
	res, err := s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	if err != nil || res.Outcomes[0].Result != "none_good_enough" {
		t.Fatalf("one site answered: %+v %v", res.Outcomes, err)
	}
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE subtitle_sites SET state = 'disabled' WHERE name != 'down'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, err = s.Search(ctx, f.movieFile, SearchOptions{}, domain.System)
	if err != nil || res.Outcomes[0].Result != "waiting" {
		t.Fatalf("only the down site: %+v %v", res.Outcomes, err)
	}
}
