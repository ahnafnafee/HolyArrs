package requests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Plex watchlist sync: people who turn it on have the
// newest entries of their Plex watchlist asked for as them, every few
// minutes, through the normal ask path (weekly limits, auto-approve,
// joining an open ask and age-rating limits all apply). Each entry is acted
// on once; only entries held back by the weekly limit, or that failed, are
// tried again. Taking an entry off the Plex watchlist changes nothing.

// KindPlexWatchlists is the scheduled Job that reads Plex watchlists.
const KindPlexWatchlists = "sync_plex_watchlists"

// DefaultPlexDiscover is Plex's discover service, where watchlists live.
const DefaultPlexDiscover = "https://discover.provider.plex.tv"

// WatchlistSize is how many of the newest watchlist entries My account shows.
const WatchlistSize = 20

// watchlistRead is how many entries one pass reads, newest added first.
// It is more than WatchlistSize so new entries are still covered if Plex
// ever ignores the sort.
const watchlistRead = 50

// watchlistTries is how often an entry that failed is tried.
const watchlistTries = 3

// Watchlist entry states.
const (
	WatchAsked     = "asked"
	WatchJoined    = "joined"
	WatchAlready   = "already"
	WatchInLibrary = "in_library"
	WatchSkipped   = "skipped"
	WatchLimit     = "limit"
	WatchFailed    = "failed"
	WatchNoMatch   = "no_match"
)

// Watchlists reads Plex watchlists and asks for what is new on them.
type Watchlists struct {
	Asks *Service
	// Token gives the Plex token HolyArrs keeps for a person ("" when it
	// keeps none). It is sent only in a header and never logged.
	Token func(ctx context.Context, userID int64) (string, error)
	// ClientID is this HolyArrs's id toward Plex (may be nil).
	ClientID func(ctx context.Context) string
	// Base is the discover service (DefaultPlexDiscover when empty).
	Base string
	// Owner gives the owner's Plex link from Settings: its token ("" when
	// none is kept) and the server people must share ("" for any). Plex
	// friends are read with it; the token goes only in a header.
	Owner func(ctx context.Context) (token, server string)
	// PlexTV lists the owner's Plex friends (DefaultPlexTV when empty).
	PlexTV string
	// Community holds Plex friends' watchlists (DefaultPlexCommunity when empty).
	Community string
	HTTP      *http.Client
}

func (w *Watchlists) base() string {
	if w.Base != "" {
		return strings.TrimRight(w.Base, "/")
	}
	return DefaultPlexDiscover
}

func (w *Watchlists) client() *http.Client {
	if w.HTTP != nil {
		return w.HTTP
	}
	// The calls carry X-Plex-Token: never let it reach another host or plain http.
	return &http.Client{Timeout: 20 * time.Second, CheckRedirect: outbound.SameOriginRedirect}
}

// Register adds the Job handler and its schedule check.
func (w *Watchlists) Register(q *jobs.Queue) {
	q.Handle(KindPlexWatchlists, w.Run)
	q.ProbeSchedule(KindPlexWatchlists, w.Probe)
}

// HasToken says whether HolyArrs keeps a Plex token for the person.
func (w *Watchlists) HasToken(ctx context.Context, userID int64) bool {
	if w == nil || w.Token == nil {
		return false
	}
	tok, err := w.Token(ctx, userID)
	return err == nil && tok != ""
}

// Probe says whether a scheduled pass has anyone to read: the Requests
// setting is on and someone turned their watchlist on, or Plex friends are
// included and someone was imported. It writes nothing and calls nobody.
func (w *Watchlists) Probe(ctx context.Context, _ time.Time) (bool, any, error) {
	ids, err := w.people(ctx)
	if err != nil || len(ids) > 0 {
		return len(ids) > 0, nil, err
	}
	due, err := w.friendsDue(ctx)
	if err != nil || due {
		return due, nil, err
	}
	why, err := w.skipReason(ctx)
	return false, why, err
}

// Skip reasons a pass with no one to read keeps.
const (
	SkipSettingOff jobs.SkipReason = "setting_off" // Request from Plex watchlists is off
	SkipNobody     jobs.SkipReason = "nobody"      // on, but no one turned theirs on
)

// skipReason says why a pass has no one to read.
func (w *Watchlists) skipReason(ctx context.Context) (jobs.SkipReason, error) {
	set, err := ReadSettings(ctx, w.Asks.Store.Read())
	if err != nil {
		return "", err
	}
	if !set.PlexWatchlists {
		return SkipSettingOff, nil
	}
	return SkipNobody, nil
}

// people are the users whose watchlist is read now (none while the
// Requests setting is off). With the everyone switch on, that is also
// everyone with a Plex token who has not chosen for themselves.
func (w *Watchlists) people(ctx context.Context) ([]int64, error) {
	db := w.Asks.Store.Read()
	set, err := ReadSettings(ctx, db)
	if err != nil || !set.PlexWatchlists {
		return nil, err
	}
	q := peopleSQL2
	if set.PlexWatchlistsEveryone {
		q = peopleSQL3
	}
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	type who struct {
		id     int64
		chosen bool
	}
	var all []who
	for rows.Next() {
		p := who{chosen: true}
		dest := []any{&p.id}
		if set.PlexWatchlistsEveryone {
			dest = append(dest, &p.chosen)
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []int64
	for _, p := range all {
		if p.chosen || w.HasToken(ctx, p.id) {
			ids = append(ids, p.id)
		}
	}
	return ids, nil
}

// Run reads one person's watchlist (params user_id, from their Check
// now) or everyone's who turned it on (the schedule). One person failing
// does not stop the others.
func (w *Watchlists) Run(ctx context.Context, r *jobs.Run) error {
	ids, err := w.people(ctx)
	if err != nil {
		return err
	}
	one, _ := r.Job.Params["user_id"].(float64)
	if one > 0 {
		var just []int64
		for _, id := range ids {
			if id == int64(one) {
				just = append(just, id)
			}
		}
		ids = just
	}
	total := PassResult{}
	covered := map[int64]bool{}
	for _, id := range ids {
		res, err := w.Pass(ctx, id)
		if err != nil {
			log.Printf("plex watchlist: user %d: %v", id, err)
			total.Failed++
		}
		total.Read += res.Read
		total.Asked += res.Asked
		if res.own {
			covered[id] = true
		}
	}
	result := map[string]any{"people": len(ids), "entries_read": total.Read, "asked": total.Asked, "people_failed": total.Failed}
	if one <= 0 {
		fr, err := w.friendsPass(ctx, covered)
		if err != nil {
			log.Printf("plex watchlist: friends: %v", err)
			result["friends_error"] = err.Error()
		}
		result["friends"], result["friends_failed"] = fr.People, fr.Failed
		result["entries_read"], result["asked"] = total.Read+fr.Read, total.Asked+fr.Asked
		if len(ids) == 0 && fr.People == 0 && err == nil {
			if why, err := w.skipReason(ctx); err == nil {
				result["skipped"] = string(why)
			}
		}
	}
	r.SetResult(result)
	return nil
}

// PassResult is what one pass did.
type PassResult struct {
	Read   int // watchlist entries read
	Asked  int // asks made or joined
	Failed int
	own    bool // read with the person's own Plex sign-in
}

// watchEntry is one movie or show on a Plex watchlist.
type watchEntry struct {
	key, kind, name string
	year            int
	ids             map[string]string // tmdb, tvdb, imdb
}

// Pass reads one person's watchlist now and acts on its new entries.
func (w *Watchlists) Pass(ctx context.Context, userID int64) (PassResult, error) {
	var res PassResult
	db := w.Asks.Store.Read()
	var name, role, perms, state, maxRating, hidden string
	var movies, shows, chosen bool
	err := db.QueryRowContext(ctx, passSQL, userID).Scan(&name, &role, &perms, &state, &maxRating, &hidden, &movies, &shows, &chosen)
	if errors.Is(err, sql.ErrNoRows) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	// Not chosen for themselves: on when the owner turned it on for
	// everyone, and then skipped quietly when it cannot be read.
	quiet := false
	if !chosen {
		set, err := ReadSettings(ctx, db)
		if err != nil {
			return res, err
		}
		if set.PlexWatchlistsEveryone {
			movies, shows, quiet = true, true, true
		}
	}
	// Hidden Library parts are skipped for this person (#1346).
	movies, shows = movies && !hidesPart(role, hidden, "movie"), shows && !hidesPart(role, hidden, "show")
	if !movies && !shows || state != "active" {
		return res, nil
	}
	p := personOf(userID, name, role, perms, maxRating)
	if p == nil {
		if quiet {
			return res, nil
		}
		return res, w.checked(ctx, userID, "Your account may not ask for titles, so your Plex watchlist is not read.")
	}
	tok := ""
	if w.Token != nil {
		if tok, err = w.Token(ctx, userID); err != nil {
			return res, err
		}
	}
	if tok == "" {
		if quiet {
			return res, nil
		}
		return res, w.checked(ctx, userID, "Link your Plex account so HolyArrs can read your watchlist.")
	}
	res.own = true
	entries, err := w.fetch(ctx, tok)
	if err != nil {
		_ = w.checked(ctx, userID, err.Error())
		return res, err
	}
	res, err = w.actOn(ctx, userID, *p, movies, shows, tok, entries)
	res.own = true
	return res, err
}

// actOn asks for a person's new watchlist entries as p, looking up missing
// ids with tok, and notes the pass.
func (w *Watchlists) actOn(ctx context.Context, userID int64, p Person, movies, shows bool, tok string, entries []watchEntry) (PassResult, error) {
	res := PassResult{Read: len(entries)}
	db := w.Asks.Store.Read()
	now := database.FormatTime(w.Asks.now())
	for _, e := range entries {
		if e.kind == "movie" && !movies || e.kind == "show" && !shows {
			continue // left for when that kind is turned on
		}
		var was string
		var tries int
		err := db.QueryRowContext(ctx, passSQL2, userID, e.key).Scan(&was, &tries)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
		seen := err == nil
		if seen && was != WatchLimit && !(was == WatchFailed && tries < watchlistTries) {
			if err := w.Asks.Store.Write(ctx, func(tx *sql.Tx) error {
				_, err := tx.Exec(passSQL3, now, userID, e.key)
				return err
			}); err != nil {
				return res, err
			}
			continue
		}
		var st, ref, note string
		var askID *int64
		lookupFailed := false
		if len(e.ids) == 0 {
			// An entry without ids: one look at its own page. When that
			// look fails (Plex down, timeout, 5xx) the entry is tried again
			// like any failed one; only a real answer without ids is no_match.
			more, err := w.fetchOne(ctx, tok, e.key)
			if err != nil {
				lookupFailed = true
				st, note = WatchFailed, "Plex did not answer when HolyArrs looked up its ids; it tries again at the next check."
			} else if len(more.ids) > 0 {
				e.ids = more.ids
			}
			if e.year == 0 {
				e.year = more.year
			}
		}
		if !lookupFailed {
			st, ref, askID, note = w.Asks.askEntry(ctx, p, e, "Plex")
		}
		if st == WatchAsked || st == WatchJoined {
			res.Asked++
		}
		if st == WatchFailed {
			tries++
		}
		var year *int
		if e.year > 0 {
			year = &e.year
		}
		if err := w.Asks.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(passSQL4,
				userID, e.key, e.kind, ref, truncateWords(e.name, 300), year, st, askID, truncateWords(note, 300), tries, now, now)
			return err
		}); err != nil {
			return res, err
		}
		if askID != nil && (st == WatchAsked || st == WatchJoined) {
			w.Asks.changed(ctx, *askID)
		}
	}
	return res, w.checked(ctx, userID, "")
}

// hidesPart says the hidden_parts JSON of a users row hides kind; never
// for the owner.
func hidesPart(role, hidden, kind string) bool {
	var list []string
	_ = json.Unmarshal([]byte(hidden), &list)
	return role != "owner" && (metadata.View{Hidden: list}).Hides(kind)
}

// personOf builds the asker from a users row; nil when they may not ask.
func personOf(id int64, name, role, perms, maxRating string) *Person {
	has := func(p string) bool { return role == "owner" || strings.Contains(perms, `"`+p+`"`) }
	if !has("ask") {
		return nil
	}
	p := &Person{UserID: id, Name: name, AutoApprove: has("auto_approve"), AutoApproveShows: has("auto_approve_shows"), AutoApproveFourK: has("auto_approve_four_k"), NoFourK: !has("ask_four_k"), NoLimit: has("approve"), Owner: role == "owner"}
	if role == "member" {
		p.MaxRating = maxRating
	}
	return p
}

// askEntry asks for one watchlist entry as p and says what came of it;
// from names whose watchlist it is.
func (s *Service) askEntry(ctx context.Context, p Person, e watchEntry, from string) (state, ref string, askID *int64, note string) {
	db := s.Store.Read()
	if e.kind == "movie" {
		tmdb := e.ids["tmdb"]
		if tmdb == "" {
			return WatchNoMatch, "", nil, from + " gave no TMDB id for it."
		}
		ref = "tmdb:" + tmdb
		var before int64
		_ = db.QueryRowContext(ctx, actSQL, tmdb, p.UserID).Scan(&before)
		if before != 0 {
			return WatchAlready, ref, &before, ""
		}
		if !s.standardOK(ctx, &p, "movie") {
			r, err := s.AskQuality(ctx, p, tmdb, "")
			return outcome(r, err, ref)
		}
		r, err := s.Ask(ctx, p, tmdb)
		return outcome(r, err, ref)
	}
	for _, k := range []string{"tvdb", "tmdb", "imdb"} {
		if e.ids[k] != "" {
			ref = k + ":" + e.ids[k]
			break
		}
	}
	if ref == "" {
		return WatchNoMatch, "", nil, from + " gave no TVDB, TMDB or IMDb id for it."
	}
	var or []string
	args := []any{p.UserID}
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if e.ids[k] != "" {
			or = append(or, "json_extract(a.source_ids, '$."+k+"') = ?")
			args = append(args, e.ids[k])
		}
	}
	var before int64
	_ = db.QueryRowContext(ctx, actSQL2+strings.Join(or, " OR ")+`) ORDER BY a.id DESC LIMIT 1`, args...).Scan(&before)
	if before != 0 {
		return WatchAlready, ref, &before, ""
	}
	if !s.standardOK(ctx, &p, "show") {
		r, err := s.AskShowQuality(ctx, p, ref, nil, nil, false, "")
		return outcome(r, err, ref)
	}
	r, err := s.AskShow(ctx, p, ref, nil)
	return outcome(r, err, ref)
}

// standardOK says p's own choice allows the Standard line of kind; one that
// does not asks on p's first allowed line instead.
func (s *Service) standardOK(ctx context.Context, p *Person, kind string) bool {
	if p.Qualities == nil && loadPersonQualities(ctx, s.Store.Read(), p) != nil {
		return false
	}
	return p.mayPick(kind, QualityStandard)
}

// outcome turns an ask's answer into an entry state.
func outcome(r Result, err error, ref string) (string, string, *int64, string) {
	var in *InLibraryError
	var le *LimitError
	switch {
	case err == nil && r.Already:
		id := r.Ask.ID
		return WatchAlready, ref, &id, ""
	case err == nil && r.Joined:
		id := r.Ask.ID
		return WatchJoined, ref, &id, ""
	case err == nil:
		id := r.Ask.ID
		return WatchAsked, ref, &id, ""
	case errors.As(err, &in):
		if in.Server != "" {
			return WatchInLibrary, ref, nil, "Skipped: it is already on " + in.Server + "."
		}
		return WatchInLibrary, ref, nil, ""
	case errors.As(err, &le):
		return WatchLimit, ref, nil, err.Error()
	case errors.Is(err, library.ErrNeverAdd), errors.Is(err, shows.ErrShowNeverAdd):
		return WatchSkipped, ref, nil, "It is on the Never add list."
	case errors.Is(err, ErrAboveLimit), errors.Is(err, ErrQualityNotOffered):
		return WatchSkipped, ref, nil, err.Error()
	}
	return WatchFailed, ref, nil, err.Error()
}

// checked notes the pass time and its problem ("" for none).
func (w *Watchlists) checked(ctx context.Context, userID int64, problem string) error {
	return w.Asks.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(checkedSQL,
			userID, database.FormatTime(w.Asks.now()), problem)
		return err
	})
}

// fetch reads the newest watchlist entries with the person's token.
func (w *Watchlists) fetch(ctx context.Context, tok string) ([]watchEntry, error) {
	return w.fetchN(ctx, tok, watchlistRead)
}

func (w *Watchlists) fetchN(ctx context.Context, tok string, n int) ([]watchEntry, error) {
	q := url.Values{"includeGuids": {"1"}, "sort": {"watchlistedAt:desc"},
		"X-Plex-Container-Start": {"0"}, "X-Plex-Container-Size": {strconv.Itoa(n)}}
	var got plexContainer
	if err := w.get(ctx, tok, "/library/sections/watchlist/all?"+q.Encode(), &got); err != nil {
		return nil, err
	}
	return got.entries(), nil
}

// fetchOne reads one entry's own page (for its ids). An error means the
// look itself failed; an answer without the entry gives an empty one.
func (w *Watchlists) fetchOne(ctx context.Context, tok, key string) (watchEntry, error) {
	var got plexContainer
	if err := w.get(ctx, tok, "/library/metadata/"+url.PathEscape(key)+"?includeGuids=1", &got); err != nil {
		return watchEntry{}, err
	}
	if es := got.entries(); len(es) > 0 {
		return es[0], nil
	}
	return watchEntry{}, nil
}

// Errors from reading a watchlist, said to the person.
var (
	ErrPlexRefused = errors.New("Plex refused the saved sign-in; link your Plex account again")
	ErrPlexDown    = errors.New("Plex did not answer; HolyArrs tries again at the next check")
	// errPlexForbidden is ErrPlexRefused from a 403, which for one friend's
	// watchlist means it is kept from friends rather than a dead sign-in.
	errPlexForbidden = fmt.Errorf("%w", ErrPlexRefused)
	// errPlexGone is Plex answering that a list it used to give is gone.
	errPlexGone = errors.New("Plex no longer offers the list of people your server is shared with")
)

func (w *Watchlists) get(ctx context.Context, tok, path string, into any) error {
	return w.call(ctx, http.MethodGet, w.base()+path, tok, nil, into, w.base(), tok)
}

// call sends one request to Plex with tok in the header and reads its JSON
// answer into into. identity names the endpoint for the outbound guard.
func (w *Watchlists) call(ctx context.Context, method, addr, tok string, body []byte, into any, identity ...string) error {
	answer, err := w.send(ctx, method, addr, tok, body, "application/json", identity...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(answer, into); err != nil {
		return errors.New("Plex sent a watchlist HolyArrs could not read")
	}
	return nil
}

// send is call without the reading: it returns Plex's answer as it came.
func (w *Watchlists) send(ctx context.Context, method, addr, tok string, body []byte, accept string, identity ...string) ([]byte, error) {
	op, err := outbound.Begin(ctx, outbound.Target{Kind: "plex_watchlist", Identity: identity})
	if err != nil {
		return nil, ErrPlexDown
	}
	result := outbound.Canceled
	defer func() { op.Finish(result) }()
	rctx, cancel := op.AttemptContext(ctx, 20*time.Second)
	defer cancel()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(rctx, method, addr, rd)
	if err != nil {
		result = outbound.TerminalFailure
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-Plex-Token", tok)
	req.Header.Set("X-Plex-Product", "HolyArrs")
	if w.ClientID != nil {
		if id := w.ClientID(ctx); id != "" {
			req.Header.Set("X-Plex-Client-Identifier", id)
		}
	}
	resp, err := w.client().Do(req)
	if err != nil {
		result = outbound.HTTPOutcome(0, err, ctx)
		return nil, ErrPlexDown
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	result = outbound.HTTPOutcome(resp.StatusCode, err, ctx)
	switch {
	case resp.StatusCode == http.StatusForbidden:
		return nil, errPlexForbidden
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrPlexRefused
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, errPlexGone
	case resp.StatusCode != http.StatusOK || err != nil:
		return nil, fmt.Errorf("Plex answered %d; HolyArrs tries again at the next check", resp.StatusCode)
	}
	result = outbound.Success
	return answer, nil
}

// plexContainer is the part of Plex's answer HolyArrs reads. Fields are
// read loosely: an id may come as a number or a string, and entries of
// other types or without a key are left out.
type plexContainer struct {
	MediaContainer struct {
		Metadata []plexMeta `json:"Metadata"`
	} `json:"MediaContainer"`
}

// plexMeta is one movie or show in a Plex answer.
type plexMeta struct {
	RatingKey flexText `json:"ratingKey"`
	GUID      flexText `json:"guid"`
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Year      flexText `json:"year"`
	Guid      []struct {
		ID string `json:"id"`
	} `json:"Guid"`
}

func (c plexContainer) entries() []watchEntry { return metaEntries(c.MediaContainer.Metadata) }

func metaEntries(ms []plexMeta) []watchEntry {
	var out []watchEntry
	for _, m := range ms {
		kind := map[string]string{"movie": "movie", "show": "show"}[strings.ToLower(m.Type)]
		key := strings.TrimSpace(string(m.RatingKey))
		if key == "" {
			key = strings.TrimSpace(string(m.GUID))
		}
		if kind == "" || key == "" {
			continue
		}
		e := watchEntry{key: key, kind: kind, name: strings.TrimSpace(m.Title), ids: map[string]string{}}
		e.year, _ = strconv.Atoi(string(m.Year))
		for _, g := range m.Guid {
			src, id, ok := strings.Cut(strings.TrimSpace(g.ID), "://")
			src = strings.ToLower(src)
			if ok && id != "" && (src == "tmdb" || src == "tvdb" || src == "imdb") && e.ids[src] == "" {
				e.ids[src] = id
			}
		}
		out = append(out, e)
	}
	return out
}

// flexText takes a JSON string or number as text.
type flexText string

// UnmarshalJSON accepts both forms because the list feed mixes them for ids.
func (f *flexText) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = flexText(s)
		return nil
	}
	var n json.Number
	if json.Unmarshal(b, &n) == nil {
		*f = flexText(n.String())
	}
	return nil
}

func truncateWords(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// WatchlistSwitches are the kinds a person has HolyArrs read.
type WatchlistSwitches struct {
	Movies bool `json:"movies"`
	Shows  bool `json:"shows"`
	// Add: what the person asks for is added to their Plex watchlist.
	Add bool `json:"add"`
}

// WatchlistItem is one watchlist entry as My account shows it.
type WatchlistItem struct {
	Name   string    `json:"name"`
	Year   *int      `json:"year,omitempty"`
	Kind   string    `json:"kind"`
	State  string    `json:"state"`
	AskID  *int64    `json:"ask_id,omitempty"`
	Note   string    `json:"note,omitempty"`
	SeenAt time.Time `json:"seen_at"`
	// URL is the title's page where the list is (WeTrakr only).
	URL string `json:"url,omitempty"`
}

// WatchlistState is a person's switches, last pass and newest entries.
type WatchlistState struct {
	WatchlistSwitches
	// Chosen: the person set their own switches (else they follow the owner).
	Chosen    bool            `json:"chosen"`
	CheckedAt *time.Time      `json:"checked_at,omitempty"`
	Error     string          `json:"error,omitempty"`
	Items     []WatchlistItem `json:"items"`
}

// ReadWatchlist reads one person's watchlist switches, last pass and the
// newest entries seen.
func ReadWatchlist(ctx context.Context, db *sql.DB, userID int64) (WatchlistState, error) {
	s := WatchlistState{Items: []WatchlistItem{}}
	var at sql.NullString
	err := db.QueryRowContext(ctx, readWatchlistSQL, userID).
		Scan(&s.Movies, &s.Shows, &s.Add, &s.Chosen, &at, &s.Error)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	if at.Valid {
		t, _ := time.Parse(database.TimeLayout, at.String)
		s.CheckedAt = &t
	}
	rows, err := db.QueryContext(ctx, readWatchlistSQL2, userID, WatchlistSize)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var it WatchlistItem
		var seen string
		if err := rows.Scan(&it.Name, &it.Year, &it.Kind, &it.State, &it.AskID, &it.Note, &seen); err != nil {
			return s, err
		}
		it.SeenAt, _ = time.Parse(database.TimeLayout, seen)
		s.Items = append(s.Items, it)
	}
	return s, rows.Err()
}

// SaveWatchlistSwitches stores which kinds a person has HolyArrs read.
func SaveWatchlistSwitches(ctx context.Context, st *database.Store, userID int64, sw WatchlistSwitches) error {
	return st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(saveWatchlistSwitchesSQL,
			userID, sw.Movies, sw.Shows, sw.Add)
		return err
	})
}
