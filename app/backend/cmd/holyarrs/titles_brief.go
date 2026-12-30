package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// listTitlesBrief writes GET /api/v1/titles?brief=1 (mediafiles.ListTitlesBrief).
func (a *handlers) listTitlesBrief(w http.ResponseWriter, r *http.Request, key string, ts []mediafiles.Title, byID bool) {
	fillText := discover.TitleTextFiller(r, a.s.Metadata, ts)
	name := func(t mediafiles.Title) string {
		v := discover.TitleView{Kind: t.Kind, Name: t.Name, CustomName: t.CustomName != nil}
		fillText(&v, t.TrustedTMDB())
		return v.Name
	}
	mediafiles.ListTitlesBrief(w, r, a.s.Store, key, ts, byID, func(t mediafiles.Title) bool {
		if p, ok := parts.ForTitleKind(t.Kind); ok && !a.partIsOn(p) && !a.s.Parts.SafeMode {
			return false // its part is off: hidden, as in the full list
		}
		return a.titleAllowed(r, t) // above a Kid's age-rating limit is hidden
	}, name)
}

// maxBriefIDs caps one ids read: a page asks for the posters of the rows it shows.
// The frontend batches to the same size (BATCH in lib/mediafiles/title-art.ts).
const maxBriefIDs = 500

// briefIDs reads the ids of GET /api/v1/titles?brief=1&ids=1,2,3, a page's
// own rows instead of the whole Library. It answers why the ask is refused,
// or "" when the ids are good.
func briefIDs(r *http.Request, brief bool, query string) ([]int64, string) {
	if !brief {
		return nil, "ids needs brief=1"
	}
	if strings.TrimSpace(query) != "" {
		return nil, "ids and q cannot be used together"
	}
	if len(r.URL.Query()["ids"]) > 1 {
		return nil, "ids can be given once"
	}
	// Counted before parsing, so a long ask is refused before any id is read.
	raw := r.URL.Query().Get("ids")
	if strings.Count(raw, ",") >= maxBriefIDs {
		return nil, "ids takes at most " + strconv.Itoa(maxBriefIDs) + " title ids"
	}
	fields := strings.Split(raw, ",")
	ids := make([]int64, 0, len(fields))
	for _, s := range fields {
		s = strings.TrimSpace(s)
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n <= 0 || s[0] == '+' {
			return nil, "ids must be title ids joined by commas"
		}
		ids = append(ids, n) // repeats are harmless: the store reads each id once
	}
	return ids, ""
}

// ownedHandlers serve the owned-title marks (mediafiles); the part switches,
// the Kid limit and the age rating check come from here.
func (a *handlers) ownedHandlers() *mediafiles.OwnedHandlers {
	return &mediafiles.OwnedHandlers{Store: a.s.Store, KidMax: a.kidMax,
		KindOn: func(kind string) bool {
			p, ok := parts.ForTitleKind(kind)
			return !ok || a.partIsOn(p) || a.s.Parts.SafeMode
		}}
}
