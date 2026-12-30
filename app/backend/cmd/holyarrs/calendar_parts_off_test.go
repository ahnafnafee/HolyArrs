package main

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// route: GET /api/v1/calendar
// route: GET /api/v1/calendar.ics
// A part turned off takes its dates off the Calendar and its feed (#2409:
// albums kept from an import stayed after Music was turned off), and they
// come back when it is turned on again.
func TestCalendarHidesPartsOff(t *testing.T) {
	f := newCtl(t, false)
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 3)
	err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		ti := &mediafiles.Title{Kind: "artist", GateDriver: "none", Name: "Quiet Lantern", SortName: "quiet lantern", Aliases: []string{}, SourceIDs: map[string]string{},
			MetadataSource: "local", NewPartsPolicy: "all", ReleaseGate: "released", MusicTypes: []string{}, WhyAdded: "by_hand", Artwork: []string{}, Status: "running", State: "active"}
		id, err := database.Insert(tx, "titles", ti, domain.System)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO parts(created_at, created_by, updated_at, updated_by, title_id, kind, name, source_ids, included, release_date)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', ?, 'album', 'Paper Harbour', '{}', 1, ?)`, id, database.FormatTime(day))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	u := f.srv.URL + "/api/v1/"
	has := func(path string) bool {
		return strings.Contains(string(do(t, "GET", u+path, "", 200)), "Paper Harbour")
	}
	if !has("calendar") || !has("calendar.ics") {
		t.Fatal("album missing while Music is on")
	}
	confirmTwice(t, u+"parts/music/off", 200)
	for _, p := range []string{"calendar", "calendar?titles=all", "calendar.ics", "calendar.ics?titles=music"} {
		if has(p) {
			t.Errorf("%s shows the album with Music off", p)
		}
	}
	do(t, "POST", u+"parts/music/on", "", 200)
	if !has("calendar") || !has("calendar.ics") {
		t.Fatal("album missing after Music is on again")
	}
}
