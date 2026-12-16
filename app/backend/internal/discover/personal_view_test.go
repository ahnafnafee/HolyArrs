package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// With the personal view on, a member's Calendar, calendar link and Coming
// this week hold what they follow and the shows they watched in the past
// year. Off, or once they are an admin, everything is there.
func TestPersonalView(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	day := now.AddDate(0, 0, 3).Truncate(24 * time.Hour)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec(q, args...); return err }); err != nil {
			t.Fatal(err)
		}
	}
	err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, name := range []string{"Followed", "Nobody's"} {
			title := mediafiles.Title{Kind: "movie", Name: name, SortName: name, MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "announced", DigitalDate: &day}
			if _, err := database.Insert(tx, "titles", &title, domain.System); err != nil {
				return err
			}
		}
		for _, name := range []string{"Watching", "Dropped"} {
			title := mediafiles.Title{Kind: "show", Name: name, SortName: name, MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "running"}
			id, err := database.Insert(tx, "titles", &title, domain.System)
			if err != nil {
				return err
			}
			epName, airDay := "One", day.Format("2006-01-02")
			ep := mediafiles.Item{TitleID: id, Kind: "episode", Numbers: mediafiles.Numbers{Season: intp(1), Episode: intp(2)}, KeepUpToDate: true, Name: &epName, AirDate: &day, AirDay: &airDay}
			if _, err := database.Insert(tx, "items", &ep, domain.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO users (id, name, role, state, created_at, updated_at, created_by, updated_by, password_hash) VALUES (7, 'member', 'member', 'active', 't', 't', '"system"', '"system"', '')`)
	exec(`INSERT INTO follows (user_id, title_id, created_at) SELECT 7, id, 't' FROM titles WHERE name = 'Followed'`)
	if err := mediaservers.SetWatchHistory(ctx, s, true, domain.System); err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]time.Time{"Watching": now.AddDate(0, -1, 0), "Dropped": now.AddDate(-2, 0, 0)} {
		exec(`INSERT INTO trakt_watch_state(user_id, account_name, title_id, kind, season, episode, plays, last_watched_at, read_at) SELECT 7, 'm', id, 'episode', 1, 1, 1, ?, 't' FROM titles WHERE name = ?`, at.Format(time.RFC3339), name)
	}

	h := testHandlers(s, metadata.Lab())
	h.UserID = func(*http.Request) int64 { return 7 }
	h.ReadCardArt = func(context.Context, [][2]string, string) map[string]CardArtRow { return nil }
	m := http.NewServeMux()
	h.Routes(m)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.ServeHTTP(w, r.WithContext(webserver.ContextWith(r.Context(), webserver.Caller{UserID: 7, Role: webserver.RoleMember})))
	}))
	t.Cleanup(srv.Close)

	all := []string{"Dropped", "Followed", "Nobody's", "Watching"}
	for _, c := range []struct {
		name, set string
		personal  bool
		want      []string
	}{
		{"off", "UPDATE users SET personal_view = 0", false, all},
		{"on", "UPDATE users SET personal_view = 1", true, []string{"Followed", "Watching"}},
		{"on, history off", "DELETE FROM settings WHERE key = 'watch_history'", true, []string{"Followed"}},
		{"on, follows nothing", "DELETE FROM follows", true, nil},
		{"on, then made an admin", "UPDATE users SET role = 'admin'", false, all},
	} {
		exec(c.set)
		var home struct {
			Soon     []HomeCard `json:"soon"`
			Personal bool       `json:"personal"`
		}
		var cal struct {
			Dates    []calendarRow `json:"dates"`
			Personal bool          `json:"personal"`
		}
		for url, out := range map[string]any{"/api/v1/home": &home, "/api/v1/calendar": &cal} {
			if err := json.Unmarshal(do(t, "GET", srv.URL+url, "", 200), out); err != nil {
				t.Fatal(err)
			}
		}
		var soon, dates, link []string
		for _, x := range home.Soon {
			soon = append(soon, x.Name)
		}
		for _, x := range cal.Dates {
			dates = append(dates, x.Name)
		}
		ics := string(do(t, "GET", srv.URL+"/api/v1/calendar.ics", "", 200))
		for _, name := range all {
			if strings.Contains(ics, name) {
				link = append(link, name)
			}
		}
		for where, got := range map[string][]string{"home": soon, "calendar": dates, "calendar link": link} {
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: %s has %v, want %v", c.name, where, got, c.want)
			}
		}
		if home.Personal != c.personal || cal.Personal != c.personal {
			t.Errorf("%s: personal is %v on Home, %v on the Calendar, want %v", c.name, home.Personal, cal.Personal, c.personal)
		}
	}
}
