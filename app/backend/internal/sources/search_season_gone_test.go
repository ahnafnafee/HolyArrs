package sources

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// goneShow is seedShow with season 1 In library, each episode with a main
// File in the state files gives it (present when not named).
func goneShow(t *testing.T, ts *tvServer, files map[string]string, protected bool) showFix {
	t.Helper()
	f := seedShow(t, ts.start(t), func(label string, sl *mediafiles.Slot) {
		if strings.HasPrefix(label, "S01") {
			sl.State = mediafiles.SlotInLibrary
		}
	})
	if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
		for label, slot := range f.slots {
			if !strings.HasPrefix(label, "S01") {
				continue
			}
			state := files[label]
			if state == "" {
				state = "present"
			}
			fl := &mediafiles.File{Protected: protected, SlotIDs: []int64{slot}, VersionID: f.verID, RelativePath: "Copper Valley/" + label + ".mkv",
				Size: 1, AddedAt: time.Now(), Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: state}
			if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE slots SET file_id = ?, good_enough = 1 WHERE id = ?", fl.ID, slot); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func searchSeasonOne(t *testing.T, f showFix, hand bool) domain.Job {
	t.Helper()
	p := map[string]any{"version_id": f.verID}
	if hand {
		// What "Get all missing" sends for each season.
		p["by_hand"], p["kept_only"] = true, true
	}
	return runKind(t, f.fixture, &Searcher{Store: f.s, PackReady: ready(true)}, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, p)
}

func queuedSlots(t *testing.T, f showFix) []int64 {
	t.Helper()
	rows, err := f.s.Read().Query("SELECT json_extract(subject, '$.id') FROM jobs WHERE kind = ? ORDER BY 1", jobs.KindSearchSlot)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// A person's season search takes the episodes whose files are gone from
// disk; before, "Get all missing" said it searched and looked for nothing.
func TestSeasonSearchTakesEpisodesGoneFromDisk(t *testing.T) {
	one := map[string]string{"S01E02": "missing"}
	for _, c := range []struct {
		name            string
		files           map[string]string
		hand, protected bool
		off             bool
		want            bool
	}{
		{name: "by hand", files: one, hand: true, want: true},
		{name: "automatic", files: one},
		{name: "protected", files: one, hand: true, protected: true},
		{name: "not kept up to date", files: one, hand: true, off: true},
		{name: "nothing gone", hand: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := goneShow(t, &tvServer{answer: func(url.Values) []string { return nil }}, c.files, c.protected)
			if c.off {
				if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
					_, err := tx.Exec("UPDATE items SET keep_up_to_date = 0 WHERE id = ?", f.items["S01E02"])
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			j := searchSeasonOne(t, f, c.hand)
			got := queuedSlots(t, f)
			if c.want != (len(got) == 1 && got[0] == f.slots["S01E02"]) || !c.want && len(got) != 0 {
				t.Fatalf("queued %v, want the gone episode: %v (%+v)", got, c.want, j.Result)
			}
		})
	}
}

// A whole season gone is asked for as a season, so one pack fills it.
func TestSeasonSearchFillsAGoneSeasonWithOnePack(t *testing.T) {
	all := map[string]string{"S01E01": "missing", "S01E02": "missing", "S01E03": "missing"}
	f := goneShow(t, &tvServer{answer: func(url.Values) []string { return []string{"Copper.Valley.S01.1080p.WEB-DL.H.264-QUILL"} }}, all, false)
	j := searchSeasonOne(t, f, true)
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		if got := f.state(t, l); got != mediafiles.SlotChosen {
			t.Errorf("%s is %s, want chosen (%+v)", l, got, j.Result)
		}
	}
}

// With nothing found the episodes rest In library, so automatic searches
// still leave them alone, as after an episode search by hand.
func TestSeasonSearchOfAGoneSeasonRestsInLibrary(t *testing.T) {
	all := map[string]string{"S01E01": "missing", "S01E02": "missing", "S01E03": "missing"}
	f := goneShow(t, &tvServer{answer: func(url.Values) []string { return nil }}, all, false)
	j := searchSeasonOne(t, f, true)
	if _, skipped := j.Result["skipped"]; skipped {
		t.Fatalf("skipped: %+v", j.Result)
	}
	for _, l := range []string{"S01E01", "S01E02", "S01E03"} {
		if got := f.state(t, l); got != mediafiles.SlotInLibrary {
			t.Errorf("%s is %s, want in_library", l, got)
		}
	}
}
