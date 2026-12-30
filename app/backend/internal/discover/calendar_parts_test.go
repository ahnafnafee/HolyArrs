package discover

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

func calendarKinds(es []library.CalendarEntry) string {
	s := ""
	for _, e := range es {
		s += e.Kind + ","
	}
	return s
}

func TestCalendarPartsOn(t *testing.T) {
	t.Parallel()
	mk := func() []library.CalendarEntry {
		return []library.CalendarEntry{{Kind: "cinema"}, {Kind: "digital"}, {Kind: "episode"}, {Kind: "album"}}
	}
	musicOff := &Handlers{PartOn: func(p parts.Part) bool { return p != parts.Music }}
	if got := calendarKinds(musicOff.calendarPartsOn(mk())); got != "cinema,digital,episode," {
		t.Errorf("music off: %q", got)
	}
	showsOff := &Handlers{PartOn: func(p parts.Part) bool { return p != parts.Shows }}
	if got := calendarKinds(showsOff.calendarPartsOn(mk())); got != "cinema,digital,album," {
		t.Errorf("shows off: %q", got)
	}
	safe := &Handlers{PartOn: func(parts.Part) bool { return false }, Parts: &parts.Control{SafeMode: true}}
	if got := calendarKinds(safe.calendarPartsOn(mk())); got != "cinema,digital,episode,album," {
		t.Errorf("safe mode: %q", got)
	}
	if got := calendarKinds((&Handlers{}).calendarPartsOn(mk())); got != "cinema,digital,episode,album," {
		t.Errorf("no control: %q", got)
	}
}
