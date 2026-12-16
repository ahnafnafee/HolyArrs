package discover

import (
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

func TestFeedEscapesAndFolds(t *testing.T) {
	t.Parallel()
	n := 2
	day := time.Date(2031, 3, 4, 0, 0, 0, 0, time.UTC)
	long := "One, Two; Three \\ " + strings.Repeat("é", 60)
	got := feed([]calendarRow{
		{CalendarEntry: library.CalendarEntry{TitleID: 7, ItemID: 9, Kind: "episode", Name: long, Season: &n, Episode: &n, AirDay: "2031-03-04", Date: day, EpisodeName: "a\nBEGIN:VEVENT"}},
		{CalendarEntry: library.CalendarEntry{TitleID: 8, Kind: "cinema", Name: "Home", Date: day.AddDate(0, 0, -9), HomeDate: &day}},
		{CalendarEntry: library.CalendarEntry{TitleID: 8, Kind: "digital", Name: "Home", Date: day, HomeDate: &day}},
		{CalendarEntry: library.CalendarEntry{TitleID: 8, Kind: "physical", Name: "Home", Date: day, HomeDate: &day}},
	}, "http://h:6262", day)
	for _, l := range strings.Split(got, "\r\n") {
		if len(l) > 75 {
			t.Errorf("line of %d bytes: %q", len(l), l)
		}
	}
	whole := strings.ReplaceAll(got, "\r\n ", "")
	for _, want := range []string{`SUMMARY:One\, Two\; Three \\ `, "é S02E02\r\n", `DESCRIPTION:a\nBEGIN:VEVENT\nhttp://h:6262/library/7`,
		"DTSTART;VALUE=DATE:20310304\r\n", "DTEND;VALUE=DATE:20310305\r\n", "UID:episode-9@holyarrs"} {
		if !strings.Contains(whole, want) {
			t.Errorf("missing %q in %s", want, whole)
		}
	}
	if n := strings.Count(whole, "\r\nBEGIN:VEVENT\r\n"); n != 2 {
		t.Errorf("%d events, want 2 (one per movie, its day at home)", n)
	}
}

func TestFeedTimedEpisode(t *testing.T) {
	t.Parallel()
	n := 1
	at := time.Date(2031, 3, 5, 1, 30, 0, 0, time.UTC)
	got := feed([]calendarRow{
		{CalendarEntry: library.CalendarEntry{TitleID: 7, ItemID: 9, Kind: "episode", Name: "S", Season: &n, Episode: &n, Date: at, Timed: true, Runtime: 45}},
		{CalendarEntry: library.CalendarEntry{TitleID: 7, ItemID: 10, Kind: "episode", Name: "S", Season: &n, Episode: &n, Date: at, Timed: true}},
	}, "http://h", at)
	for _, want := range []string{"DTSTART:20310305T013000Z\r\nDTEND:20310305T021500Z", "DTSTART:20310305T013000Z\r\nDTEND:20310305T023000Z", "METHOD:PUBLISH"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}
