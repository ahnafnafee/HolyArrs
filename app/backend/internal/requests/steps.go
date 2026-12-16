package requests

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Step says where an approved ask is right now, from the server's own
// records: what the Requests page shows when it has no live detail,
// and all the people who asked see (no percent, no download names).
type Step struct {
	// Kind is searching, downloading, importing, waiting_on_admin,
	// waiting (nothing found yet), not_out (nothing out yet) or not_kept
	// (what is missing is not kept up to date, so nobody looks for it).
	Kind string `json:"kind"`
	// Text is why it waits, as the search last said it (people who approve only).
	Text string `json:"text,omitempty"`
	// SearchedAt is when it was last looked for (waiting only).
	SearchedAt *time.Time `json:"searched_at,omitempty"`
	// NextSearch is when the search for missing looks next, for an ask not
	// looked for yet (waiting only; empty when that search is off).
	NextSearch *time.Time `json:"next_search,omitempty"`
	// Failed says every missing part was downloaded and failed (waiting only):
	// it is looked for again, but nothing has come yet.
	Failed bool `json:"failed,omitempty"`
	// OutAt is the first date something not out yet comes out (not_out only,
	// when it is known).
	OutAt *time.Time `json:"out_at,omitempty"`
}

// AddSteps fills Step on approved asks that are not in the Library yet.
// staff keeps the search's own words for why an ask waits.
func (s *Service) AddSteps(ctx context.Context, vs []View, staff bool) {
	r := &stepReader{db: s.Store.Read(), stmts: map[string]*sql.Stmt{}}
	defer r.close()
	for i := range vs {
		v := &vs[i]
		if v.State != domain.AskApproved || v.TitleID == nil {
			continue
		}
		if st, ok := r.step(ctx, *v); ok {
			if !staff {
				st.Text = ""
			}
			v.Step = &st
		}
	}
}

// stepReader reads the steps of one list of asks. What the asks share is
// read once: the searches waiting or running, the next search for missing,
// and each statement, prepared the first time an ask needs it.
type stepReader struct {
	db       *sql.DB
	stmts    map[string]*sql.Stmt
	searches *liveSearches
	next     *time.Time
	nextRead bool
}

func (r *stepReader) close() {
	for _, st := range r.stmts {
		_ = st.Close()
	}
}

func (r *stepReader) stmt(ctx context.Context, q string) (*sql.Stmt, error) {
	if st, ok := r.stmts[q]; ok {
		return st, nil
	}
	st, err := r.db.PrepareContext(ctx, q)
	if err == nil {
		r.stmts[q] = st
	}
	return st, err
}

// nextSearch is when the search for missing looks next; nil when it is off.
func (r *stepReader) nextSearch(ctx context.Context) *time.Time {
	if !r.nextRead {
		r.nextRead = true
		var next sql.NullString
		var on bool
		if r.db.QueryRowContext(ctx, stepOfSQL3).Scan(&next, &on) == nil && on {
			if t, ok := parseAt(next); ok {
				r.next = &t
			}
		}
	}
	return r.next
}

// step reads where the ask's own part of the title is (its seasons or
// episodes, its albums, its 4K or plain copy), over the items the searcher
// would look for: a decision waiting on a person first, then an import, a
// download, a search (or a found release waiting out its delay), and else
// why nothing is coming yet; else that what is missing is not kept up to
// date. Nothing left to get (or a failed read): no step.
func (r *stepReader) step(ctx context.Context, v View) (Step, bool) {
	titleID := *v.TitleID
	part, partArgs := askPart(v)
	args := append([]any{titleID}, partArgs...)
	read, err := r.stmt(ctx, stepOfSQL+part)
	if err != nil {
		return Step{}, false
	}
	rows, err := read.QueryContext(ctx, args...)
	if err != nil {
		return Step{}, false
	}
	defer rows.Close()
	seen := map[mediafiles.SlotState]bool{}
	var slotIDs, partIDs []int64
	reason, missing, failed := "", 0, 0
	var searched, outAt *time.Time
	for rows.Next() {
		var id, part int64
		var state, why string
		var at, air sql.NullString
		if rows.Scan(&id, &state, &why, &part, &at, &air) != nil {
			continue
		}
		st := mediafiles.SlotState(state)
		seen[st] = true
		slotIDs = append(slotIDs, id)
		if part > 0 {
			partIDs = append(partIDs, part)
		}
		switch st {
		case mediafiles.SlotNotOutYet:
			if t, ok := parseAt(air); ok && (outAt == nil || t.Before(*outAt)) {
				outAt = &t
			}
		case mediafiles.SlotWanted, mediafiles.SlotBetterWanted, mediafiles.SlotFailed, mediafiles.SlotRejected:
			missing++
			if st == mediafiles.SlotFailed {
				failed++
			}
			// Only a search's own words say why nothing came: a slot never
			// looked for still has the reason it is wanted ("aired …").
			if t, ok := parseAt(at); ok {
				if reason == "" && why != "" {
					reason = why
				}
				if searched == nil || t.After(*searched) {
					searched = &t
				}
			}
		}
	}
	if rows.Err() != nil {
		return Step{}, false
	}
	switch {
	case seen[mediafiles.SlotNeedsADecision]:
		return Step{Kind: "waiting_on_admin"}, true
	case seen[mediafiles.SlotImporting]:
		return Step{Kind: "importing"}, true
	case seen[mediafiles.SlotChosen] || seen[mediafiles.SlotDownloading] || seen[mediafiles.SlotStalled]:
		return Step{Kind: "downloading"}, true
	// Held: a release was found and waits out the Pick rules' delay; it is
	// grabbed by itself, nobody has to act.
	case seen[mediafiles.SlotSearching] || seen[mediafiles.SlotHeld] || r.searchQueued(ctx, titleID, slotIDs, partIDs):
		return Step{Kind: "searching"}, true
	case missing > 0:
		st := Step{Kind: "waiting", Text: reason, SearchedAt: searched, Failed: failed == missing}
		if searched == nil {
			st.NextSearch = r.nextSearch(ctx)
		}
		return st, true
	case seen[mediafiles.SlotNotOutYet]:
		return Step{Kind: "not_out", OutAt: outAt}, true
	// Future seasons only, and no next episode listed yet: it waits for one,
	// it is not being got.
	case v.Kind == "show" && v.FutureOnly:
		return Step{Kind: "not_out"}, true
	}
	// Nothing kept is left to get, but some of what was asked is missing
	// and switched off: nobody looks for it, so it would never come.
	if r.partNotKept(ctx, v, part, args) {
		return Step{Kind: "not_kept"}, true
	}
	return Step{}, false
}

// partNotKept says some of the ask's own part is missing and not kept up to
// date. A whole-show ask covers the regular seasons, not the specials.
func (r *stepReader) partNotKept(ctx context.Context, v View, part string, args []any) bool {
	q := stepNotKeptSQL + part
	if v.Kind == "show" && len(v.Seasons) == 0 && len(v.Episodes) == 0 {
		q += " AND p.number > 0"
	}
	// A whole-artist ask covers the albums the artist includes; an album
	// the ask names counts even when it was left out later.
	if v.Kind == "artist" && !strings.Contains(part, "musicbrainz") {
		q += " AND p.included = 1"
	}
	read, err := r.stmt(ctx, q)
	if err != nil {
		return false
	}
	var n int
	if err := read.QueryRowContext(ctx, args...).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// askPart is the filter (and its arguments) for the ask's own part of
// its title: its copy (4K or plain), its seasons or episodes, its albums.
func askPart(v View) (string, []any) {
	q := ""
	var args []any
	if v.Kind == "movie" || v.Kind == "show" {
		// The ask's own copy only: the 4K copy for a 4K ask, else the others.
		if v.FourK {
			q += " AND " + stepOfSQL2
		} else {
			q += " AND NOT " + stepOfSQL2
		}
	}
	switch v.Kind {
	case "show":
		var or []string
		if len(v.Seasons) > 0 {
			or = append(or, "p.number IN ("+marks(len(v.Seasons))+")")
			for _, n := range v.Seasons {
				args = append(args, n)
			}
		}
		for _, e := range v.Episodes {
			if len(e.Episodes) == 0 {
				continue
			}
			or = append(or, "(p.number = ? AND json_extract(i.numbers, '$.episode') IN ("+marks(len(e.Episodes))+"))")
			args = append(args, e.Season)
			for _, n := range e.Episodes {
				args = append(args, n)
			}
		}
		if len(or) > 0 {
			q += " AND (" + strings.Join(or, " OR ") + ")"
		}
	case "artist":
		var ids []any
		for _, al := range v.Albums {
			if al.MBID != "" {
				ids = append(ids, al.MBID)
			}
		}
		if len(ids) > 0 {
			q += " AND json_extract(p.source_ids, '$.musicbrainz') IN (" + marks(len(ids)) + ")"
			args = append(args, ids...)
		}
	}
	return q, args
}

// searchQueued says a search for the title is waiting or running: the
// one an approval starts (its scan or refresh first), or one for a slot,
// season or album of it.
func (r *stepReader) searchQueued(ctx context.Context, titleID int64, slotIDs, partIDs []int64) bool {
	if r.searches == nil {
		r.searches = readLiveSearches(ctx, r.db)
	}
	l := r.searches
	return l.titles[titleID] ||
		slices.ContainsFunc(slotIDs, func(id int64) bool { return l.slots[id] }) ||
		slices.ContainsFunc(partIDs, func(id int64) bool { return l.parts[id] })
}

// parseAt reads a stored time (the store's layout, or any RFC 3339 one).
func parseAt(at sql.NullString) (time.Time, bool) {
	if !at.Valid || at.String == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(database.TimeLayout, at.String); err == nil {
		return t, true
	}
	t, err := time.Parse(time.RFC3339Nano, at.String)
	return t, err == nil
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }
