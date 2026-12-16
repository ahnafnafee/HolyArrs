package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

// WeTrakr watchlist sync. WeTrakr's watchlist is its "planning" list. A
// person who signed in (wetrakr_signin.go) may turn on two things:
//
//   - what they ask for is added to their watchlist, unless it is already
//     in one of their WeTrakr lists (adding would move it out of that list);
//     a turned-down or taken-back ask removes only what HolyArrs added;
//   - movies, shows or both on their watchlist are asked for as them, through
//     the normal ask path, each once. The watchlist is read only when WeTrakr
//     says it changed or an entry waits for another try.

// KindWetrakr is the scheduled Job that reads WeTrakr watchlists.
const KindWetrakr = "sync_wetrakr_watchlists"

// wetrakrPages bounds one read of a watchlist (100 titles a page).
const wetrakrPages = 30

// wetrakrRetry is how long an entry that could not be asked for waits before
// the watchlist is read again for it (WeTrakr allows few requests a day).
const wetrakrRetry = 6 * time.Hour

// Register adds the Job handler and its schedule check.
func (w *Wetrakr) Register(q *jobs.Queue) {
	q.Handle(KindWetrakr, w.Run)
	q.ProbeSchedule(KindWetrakr, w.Probe)
}

func (w *Wetrakr) readers(ctx context.Context) ([]int64, error) {
	if w.ClientID(ctx) == "" {
		return nil, nil
	}
	rows, err := w.Asks.Store.Read().QueryContext(ctx, wtReadersSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var active []int64
	for _, id := range ids {
		a, ok, err := accounts.ReadAsker(ctx, w.Asks.Store.Read(), id)
		if err != nil {
			return nil, err
		}
		if ok && a.State == "active" {
			active = append(active, id)
		}
	}
	return active, nil
}

// Probe says whether a scheduled pass has anyone to read. It writes nothing
// and calls nobody.
func (w *Wetrakr) Probe(ctx context.Context, _ time.Time) (bool, any, error) {
	ids, err := w.readers(ctx)
	if err != nil || len(ids) > 0 {
		return len(ids) > 0, nil, err
	}
	if w.ClientID(ctx) == "" {
		return false, SkipSettingOff, nil
	}
	return false, SkipNobody, nil
}

// Run reads one person's watchlist (params user_id, from Check now) or
// everyone's who turned it on. One person failing does not stop the others.
func (w *Wetrakr) Run(ctx context.Context, r *jobs.Run) error {
	ids, err := w.readers(ctx)
	if err != nil {
		return err
	}
	if one, _ := r.Job.Params["user_id"].(float64); one > 0 {
		var just []int64
		for _, id := range ids {
			if id == int64(one) {
				just = append(just, id)
			}
		}
		ids = just
	}
	total := PassResult{}
	for _, id := range ids {
		res, err := w.Pass(ctx, id)
		if err != nil {
			log.Printf("wetrakr: user %d: %v", id, err)
			total.Failed++
		}
		total.Read += res.Read
		total.Asked += res.Asked
	}
	r.SetResult(map[string]any{"people": len(ids), "entries_read": total.Read, "asked": total.Asked, "people_failed": total.Failed})
	return nil
}

func (w *Wetrakr) checked(ctx context.Context, userID int64, problem string) error {
	return wtExec(ctx, w.Asks.Store, wtCheckedSQL, database.FormatTime(w.Asks.now()), truncateWords(problem, 300), userID)
}

// get reads path as the person with token; a refused token ends the sign-in.
func (w *Wetrakr) get(ctx context.Context, userID int64, token, path string, into any) (http.Header, error) {
	res, err := w.call(ctx, http.MethodGet, path, token, nil, into)
	if err != nil {
		return nil, err
	}
	return res.header, w.refused(ctx, userID, token, res)
}

// refused turns an answer that is not a success into words.
func (w *Wetrakr) refused(ctx context.Context, userID int64, token string, res wetrakrAnswer) error {
	switch {
	case res.status >= 200 && res.status < 300:
		return nil
	case res.status == http.StatusUnauthorized && res.code == "TOKEN_REVOKED":
		return w.revoked(ctx, userID, token)
	case res.status == http.StatusUnauthorized && res.code == "INVALID_TOKEN":
		// Refresh at the next call; a refused refresh ends the sign-in.
		if err := wtExec(ctx, w.Asks.Store, wtExpireSQL, userID); err != nil {
			return err
		}
		return errors.New("WeTrakr refused the sign-in token; HolyArrs tries again later")
	case res.status == http.StatusTooManyRequests:
		return errors.New("WeTrakr's request limit is reached; HolyArrs tries again later")
	case res.status == http.StatusLocked:
		return errors.New("WeTrakr has locked the app key; see Request rules")
	}
	return fmt.Errorf("WeTrakr answered %d", res.status)
}

// revoked ends the sign-in when token is still the person's: a refresh or a
// sign-out meanwhile makes the refusal of an older token mean nothing.
func (w *Wetrakr) revoked(ctx context.Context, userID int64, token string) error {
	l := w.lock(userID)
	l.Lock()
	defer l.Unlock()
	p, err := readWetrakrPerson(ctx, w.Asks.Store.Read(), userID)
	if err != nil {
		return err
	}
	tok, err := w.tokens(ctx, p.secret)
	if err != nil {
		return err
	}
	if tok.Access == token {
		if err := endWetrakrSignIn(ctx, w.Asks.Store, userID, ErrWetrakrSignedOut.Error()); err != nil {
			return err
		}
	}
	return ErrWetrakrSignedOut
}

// wetrakrIDs are a title's ids as WeTrakr sends and takes them.
type wetrakrIDs struct {
	TMDB int64  `json:"tmdb,omitempty"`
	TVDB int64  `json:"tvdb,omitempty"`
	IMDB string `json:"imdb,omitempty"`
}

func (i wetrakrIDs) strings() map[string]string {
	m := map[string]string{}
	if i.TMDB > 0 {
		m["tmdb"] = strconv.FormatInt(i.TMDB, 10)
	}
	if i.TVDB > 0 {
		m["tvdb"] = strconv.FormatInt(i.TVDB, 10)
	}
	if i.IMDB != "" {
		m["imdb"] = i.IMDB
	}
	return m
}

// shares says whether both name the same title.
func (i wetrakrIDs) shares(o wetrakrIDs) bool {
	return i.TMDB > 0 && i.TMDB == o.TMDB || i.TVDB > 0 && i.TVDB == o.TVDB || i.IMDB != "" && i.IMDB == o.IMDB
}

type wetrakrTitle struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	ReleaseDate  string     `json:"release_date"`
	FirstAirDate string     `json:"first_air_date"`
	IDs          wetrakrIDs `json:"ids"`
}

func (t wetrakrTitle) entry(kind string) watchEntry {
	e := watchEntry{key: kind + ":" + strconv.FormatInt(t.ID, 10), kind: kind, name: t.Title, ids: t.IDs.strings()}
	date := t.ReleaseDate
	if kind == "show" {
		date = t.FirstAirDate
	}
	if len(date) >= 4 {
		e.year, _ = strconv.Atoi(date[:4])
	}
	return e
}

// watchlist reads all of one kind of the person's watchlist, newest first.
func (w *Wetrakr) watchlist(ctx context.Context, userID int64, token, kind string) ([]watchEntry, error) {
	var out []watchEntry
	for page := 1; page <= wetrakrPages; page++ {
		var got []wetrakrTitle
		h, err := w.get(ctx, userID, token, fmt.Sprintf("/sync/tracking/planning/%ss?limit=100&page=%d", kind, page), &got)
		if err != nil {
			return nil, err
		}
		for _, t := range got {
			if t.ID > 0 {
				out = append(out, t.entry(kind))
			}
		}
		pages, _ := strconv.Atoi(h.Get("X-Pagination-Page-Count"))
		if len(got) == 0 || page >= pages {
			break
		}
	}
	return out, nil
}

// Pass reads one person's watchlist when it changed and acts on its new
// entries.
func (w *Wetrakr) Pass(ctx context.Context, userID int64) (PassResult, error) {
	var res PassResult
	db := w.Asks.Store.Read()
	a, ok, err := accounts.ReadAsker(ctx, db, userID)
	if err != nil || !ok {
		return res, err
	}
	mine, err := readWetrakrPerson(ctx, db, userID)
	if err != nil {
		return res, err
	}
	// Hidden Library parts are skipped for this person (#1346).
	movies, shows := mine.movies && !hidesPart(a.Role, a.HiddenParts, "movie"), mine.shows && !hidesPart(a.Role, a.HiddenParts, "show")
	if !movies && !shows || a.State != "active" {
		return res, nil
	}
	p := personOf(userID, a.Name, a.Role, a.Perms, a.MaxRating)
	if p == nil {
		return res, w.checked(ctx, userID, "Your account may not ask for titles, so your WeTrakr watchlist is not read.")
	}
	token, err := w.access(ctx, userID)
	if err != nil {
		_ = w.checked(ctx, userID, err.Error())
		return res, err
	}
	if token == "" {
		return res, nil
	}
	fail := func(err error) (PassResult, error) {
		_ = w.checked(ctx, userID, err.Error())
		return res, err
	}
	var last struct {
		Movies struct {
			Planning string `json:"last_tracking_planning_at"`
		} `json:"movies"`
		Shows struct {
			Planning string `json:"last_tracking_planning_at"`
		} `json:"shows"`
	}
	if _, err := w.get(ctx, userID, token, "/sync/last_activities", &last); err != nil {
		return fail(err)
	}
	// An empty stamp means "not read yet", so "never changed" is kept as "-".
	stamp := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	stampMovies, stampShows := mine.stampMovies, mine.stampShows
	var entries []watchEntry
	var read []string
	for _, k := range []struct {
		on        bool
		kind, now string
		was       *string
	}{{movies, "movie", stamp(last.Movies.Planning), &stampMovies}, {shows, "show", stamp(last.Shows.Planning), &stampShows}} {
		if !k.on {
			continue
		}
		var waiting int
		if err := db.QueryRowContext(ctx, wtRetrySQL, userID, k.kind, WatchLimit, WatchFailed, watchlistTries,
			database.FormatTime(w.Asks.now().Add(-wetrakrRetry))).Scan(&waiting); err != nil {
			return res, err
		}
		if k.now == *k.was && waiting == 0 {
			continue
		}
		got, err := w.watchlist(ctx, userID, token, k.kind)
		if err != nil {
			return fail(err)
		}
		entries, *k.was = append(entries, got...), k.now
		read = append(read, k.kind)
	}
	res.Read = len(entries)
	now := database.FormatTime(w.Asks.now())
	// Oldest first, so a weekly limit takes them in the order they were added.
	for i := len(entries) - 1; i >= 0; i-- {
		asked, err := w.act(ctx, *p, entries[i], now)
		if err != nil {
			return res, err
		}
		if asked {
			res.Asked++
		}
	}
	// A title taken off the watchlist is no longer waiting for another try.
	for _, kind := range read {
		if err := wtExec(ctx, w.Asks.Store, wtDropWaitingSQL, userID, kind, WatchLimit, WatchFailed, watchlistTries, now); err != nil {
			return res, err
		}
	}
	if err := wtExec(ctx, w.Asks.Store, wtStampsSQL, stampMovies, stampShows, userID); err != nil {
		return res, err
	}
	return res, w.checked(ctx, userID, "")
}

// act asks for one watchlist entry and keeps what came of it. It holds the
// person's turn, so the push for the new ask finds the entry kept.
func (w *Wetrakr) act(ctx context.Context, p Person, e watchEntry, now string) (bool, error) {
	l := w.turn(p.UserID)
	l.Lock()
	defer l.Unlock()
	db := w.Asks.Store.Read()
	// HolyArrs put it there for an ask since taken back or turned down, and
	// taking it off failed: take it off, do not ask for it again.
	var gone int64
	err := db.QueryRowContext(ctx, wtGoneSQL, p.UserID, e.kind+"|tmdb:"+e.ids["tmdb"], e.kind+"|tvdb:"+e.ids["tvdb"],
		e.kind+"|imdb:"+e.ids["imdb"]).Scan(&gone)
	if err == nil {
		return false, w.takeOff(ctx, gone, p.UserID)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var was string
	var tries int
	err = db.QueryRowContext(ctx, wtItemSQL, p.UserID, e.key).Scan(&was, &tries)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if err == nil && was != WatchLimit && !(was == WatchFailed && tries < watchlistTries) {
		return false, nil
	}
	st, _, askID, note := w.Asks.askEntry(ctx, p, e, "WeTrakr")
	if st == WatchFailed {
		tries++
	}
	var year *int
	if e.year > 0 {
		year = &e.year
	}
	if err := wtExec(ctx, w.Asks.Store, wtSaveItemSQL, p.UserID, e.key, e.kind, truncateWords(e.name, 300), year, st, askID,
		truncateWords(note, 300), tries, now, now); err != nil {
		return false, err
	}
	asked := st == WatchAsked || st == WatchJoined
	if asked && askID != nil {
		w.Asks.changed(ctx, *askID)
	}
	return asked, nil
}

// Push adds an ask's title to the WeTrakr watchlist of each person, or takes
// it off again. Nothing here may fail an ask: problems are only logged.
func (w *Wetrakr) Push(ctx context.Context, add bool, askID int64, users []int64) {
	if w.ClientID(ctx) == "" {
		return
	}
	for _, u := range users {
		// One at a time per person: WeTrakr takes few writes at once, and a
		// take-back must not overtake its add.
		l := w.turn(u)
		l.Lock()
		var err error
		if add {
			err = w.pushAdd(ctx, askID, u)
		} else {
			err = w.takeOff(ctx, askID, u)
		}
		l.Unlock()
		if err != nil {
			log.Printf("wetrakr: ask %d, user %d: %v", askID, u, err)
		}
	}
}

// wetrakrItem is one title of a write.
type wetrakrItem struct {
	IDs    wetrakrIDs `json:"ids"`
	Status string     `json:"status"`
}

// write sends one title to path ("/sync/tracking" or its remove) and says
// whether anything changed.
func (w *Wetrakr) write(ctx context.Context, userID int64, token, path, kind string, ids wetrakrIDs) (bool, error) {
	body := map[string]any{kind + "s": []wetrakrItem{{IDs: ids, Status: "planning"}}}
	var got struct {
		Added struct {
			Total int `json:"total"`
		} `json:"added"`
		NotFound map[string][]json.RawMessage `json:"notFound"`
	}
	res, err := w.call(ctx, http.MethodPost, path, token, body, &got)
	if err != nil {
		return false, err
	}
	if err := w.refused(ctx, userID, token, res); err != nil {
		return false, err
	}
	if len(got.NotFound[kind+"s"]) > 0 {
		return false, errors.New("WeTrakr does not know this title")
	}
	return got.Added.Total > 0, nil
}

// wetrakrLists are every tracking list a title of kind can be in.
func wetrakrLists(kind string) []string {
	if kind == "show" {
		return []string{"planning", "watched", "dropped", "watching", "waiting", "hold"}
	}
	return []string{"planning", "watched", "dropped"}
}

// listed says whether the title is in any of these lists of the person's.
func (w *Wetrakr) listed(ctx context.Context, userID int64, token, kind string, ids wetrakrIDs, lists ...string) (bool, error) {
	for _, list := range lists {
		after := ""
		for page := 0; page < wetrakrPages; page++ {
			var got []struct {
				IDs wetrakrIDs `json:"ids"`
			}
			h, err := w.get(ctx, userID, token, "/sync/tracking/"+list+"/"+kind+"s?compact=true&limit=5000"+after, &got)
			if err != nil {
				return false, err
			}
			for _, t := range got {
				if t.IDs.shares(ids) {
					return true, nil
				}
			}
			next := h.Get("X-Pagination-Next")
			if next == "" {
				break
			}
			after = "&after=" + url.QueryEscape(next)
		}
	}
	return false, nil
}

func (w *Wetrakr) pushAdd(ctx context.Context, askID, userID int64) error {
	db := w.Asks.Store.Read()
	mine, err := readWetrakrPerson(ctx, db, userID)
	if err != nil || !mine.add || mine.secret == 0 {
		return err
	}
	var still, fromList int
	if err := db.QueryRowContext(ctx, wtStillSQL, askID, userID).Scan(&still); err != nil || still == 0 {
		return err // taken back or turned down meanwhile
	}
	if err := db.QueryRowContext(ctx, wtFromListSQL, userID, askID).Scan(&fromList); err != nil || fromList > 0 {
		return err // it was asked for from the watchlist, so it is there
	}
	var ref, saved string
	if err := db.QueryRowContext(ctx, wtHaveSQL, userID, askID).Scan(&ref, &saved); !errors.Is(err, sql.ErrNoRows) {
		return err // already added for this ask, or the read failed
	}
	var kind, name, askRef, src string
	var year sql.NullInt64
	if err := db.QueryRowContext(ctx, addAskSQL, askID).Scan(&kind, &name, &year, &askRef, &src); err != nil {
		return err
	}
	if kind != "movie" && kind != "show" {
		return nil
	}
	ids, ref := wetrakrAskIDs(kind, askRef, src)
	if ref == "" {
		return nil
	}
	token, err := w.access(ctx, userID)
	if err != nil || token == "" {
		return err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	// Another ask of theirs for this title (another quality) already put it
	// there: keep this one against it too.
	var others int
	if err := db.QueryRowContext(ctx, wtOthersSQL, userID, ref, askID).Scan(&others); err != nil {
		return err
	}
	if others == 0 {
		have, err := w.listed(ctx, userID, token, kind, ids, wetrakrLists(kind)...)
		if err != nil || have {
			return err
		}
		added, err := w.write(ctx, userID, token, "/sync/tracking", kind, ids)
		if err != nil || !added {
			return err
		}
	}
	return wtExec(ctx, w.Asks.Store, wtAddSaveSQL, userID, askID, ref, string(raw), database.FormatTime(w.Asks.now()))
}

// wetrakrAskIDs reads an ask's ids and the name HolyArrs keeps the title
// under ("" when it has none WeTrakr takes).
func wetrakrAskIDs(kind, ref, source string) (wetrakrIDs, string) {
	all := map[string]string{}
	var more map[string]string
	_ = json.Unmarshal([]byte(source), &more)
	for k, v := range more {
		all[strings.ToLower(k)] = v
	}
	if k, v, ok := strings.Cut(ref, ":"); ok && all[k] == "" {
		all[k] = v
	}
	var ids wetrakrIDs
	ids.TMDB, _ = strconv.ParseInt(all["tmdb"], 10, 64)
	ids.TVDB, _ = strconv.ParseInt(all["tvdb"], 10, 64)
	ids.IMDB = all["imdb"]
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if v := ids.strings()[k]; v != "" {
			return ids, kind + "|" + k + ":" + v
		}
	}
	return ids, ""
}

// takeOff removes what HolyArrs added for an ask, while it is still on the
// watchlist: a title the person moved to another list stays there. A failed
// removal keeps the row, so the next read tries again.
func (w *Wetrakr) takeOff(ctx context.Context, askID, userID int64) error {
	db := w.Asks.Store.Read()
	var ref, saved string
	if err := db.QueryRowContext(ctx, wtHaveSQL, userID, askID).Scan(&ref, &saved); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var others int
	if err := db.QueryRowContext(ctx, wtOthersSQL, userID, ref, askID).Scan(&others); err != nil {
		return err
	}
	if others == 0 { // another ask of theirs still wants it there
		var ids wetrakrIDs
		_ = json.Unmarshal([]byte(saved), &ids)
		kind, _, _ := strings.Cut(ref, "|")
		token, err := w.access(ctx, userID)
		if err != nil {
			return err
		}
		if token != "" {
			there, err := w.listed(ctx, userID, token, kind, ids, "planning")
			if err != nil {
				return err
			}
			if there {
				if _, err := w.write(ctx, userID, token, "/sync/tracking/remove", kind, ids); err != nil {
					return err
				}
			}
		}
	}
	return wtExec(ctx, w.Asks.Store, wtAddDeleteSQL, userID, askID)
}
