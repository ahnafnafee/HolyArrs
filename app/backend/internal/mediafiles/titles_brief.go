package mediafiles

import (
	"net/http"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// TitleBrief is one entry of GET /api/v1/titles?brief=1: only what Downloads,
// History and the Calendar read (posters, names, kinds, a movie's dates and
// its slot states), with the same part and Kid filters as the full list. The
// full list builds every title's seasons, artist facts, versions and asks;
// these pages need about a tenth of its bytes.
type TitleBrief struct {
	ID           int64       `json:"id"`
	Kind         string      `json:"kind"`
	Name         string      `json:"name"`
	Artwork      []string    `json:"artwork"`
	CinemaDate   *time.Time  `json:"cinema_date,omitempty"`
	DigitalDate  *time.Time  `json:"digital_date,omitempty"`
	PhysicalDate *time.Time  `json:"physical_date,omitempty"`
	Slots        []BriefSlot `json:"slots"`
}

// BriefSlot is one movie slot's state in a TitleBrief.
type BriefSlot struct {
	State string `json:"state"`
}

// ListTitlesBrief writes the brief titles list of ts and records its ETag
// under key when non-empty; keep says whether a title is shown (its part is
// on and it fits a Kid's limit), name gives the name in the page's language.
// byID says ts are the few titles a page asked for by id, so only their slots
// are read.
func ListTitlesBrief(w http.ResponseWriter, r *http.Request, store *database.Store, key string, ts []Title, byID bool, keep func(Title) bool, name func(Title) string) {
	// Like the full list, only movies carry their slots (all of them, by id).
	var ids []int64
	if byID {
		ids = make([]int64, 0, len(ts))
		for _, t := range ts {
			ids = append(ids, t.ID)
		}
	}
	slots, err := briefSlotStates(r.Context(), store, ids)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	out := []TitleBrief{}
	for _, t := range ts {
		if !keep(t) {
			continue
		}
		b := TitleBrief{ID: t.ID, Kind: t.Kind, Name: name(t), Artwork: artworkLinks(t.Artwork),
			CinemaDate: t.CinemaDate, DigitalDate: t.DigitalDate, PhysicalDate: t.PhysicalDate, Slots: slots[t.ID]}
		if b.Slots == nil {
			b.Slots = []BriefSlot{}
		}
		out = append(out, b)
	}
	webserver.WriteKeyedJSON(w, r, key, map[string]any{"titles": out})
}
