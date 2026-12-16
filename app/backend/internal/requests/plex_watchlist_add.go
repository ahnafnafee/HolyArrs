package requests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Adding to the Plex watchlist: what a person asks for (or joins)
// goes onto their Plex watchlist, once the owner allows it in Request rules and
// the person turned it on. A turned-down or taken-back ask takes it off again,
// but only when HolyArrs put it there (plex_watchlist_added). The watchlist
// read (plex_watchlist.go) marks such a title "You asked before", so the two
// never loop.

// watchlistPush acts on an ask Event: made and joined add, turned down and
// taken back remove. It never holds up the ask.
func (s *Service) watchlistPush(ctx context.Context, e *domain.Event) {
	if s.WatchAdd == nil {
		return
	}
	id, _ := e.Data["ask_id"].(int64)
	if id == 0 {
		return
	}
	var users []int64
	add := false
	switch e.Kind {
	case domain.EventAskMade, domain.EventAskJoined:
		add = true
		users, _ = e.Data["asked_by_ids"].([]int64)
	case domain.EventAskTurnedDown:
		users, _ = e.Data["asked_by_ids"].([]int64)
	case domain.EventAskWithdrawn:
		users, _ = e.Data["gone_ids"].([]int64)
	default:
		return
	}
	if len(users) == 0 {
		return
	}
	s.sending.Add(1)
	go func() {
		defer s.sending.Done()
		jobs.Guard("plex watchlist add", func() {
			c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
			defer cancel()
			s.WatchAdd(c, add, id, users)
		})
	}()
}

// favouriteBack takes the Jellyfin or Emby favourite off again when an ask is
// turned down or taken back. It never holds up the ask.
func (s *Service) favouriteBack(ctx context.Context, e *domain.Event) {
	var users []int64
	switch e.Kind {
	case domain.EventAskTurnedDown:
		users, _ = e.Data["asked_by_ids"].([]int64)
	case domain.EventAskWithdrawn:
		users, _ = e.Data["gone_ids"].([]int64)
	}
	id, _ := e.Data["ask_id"].(int64)
	if s.Unfavourite == nil || id == 0 || len(users) == 0 {
		return
	}
	s.sending.Add(1)
	go func() {
		defer s.sending.Done()
		jobs.Guard("media favourites", func() {
			s.Unfavourite(context.WithoutCancel(ctx), id, users)
		})
	}()
}

// Push adds an ask's title to the Plex watchlist of each person, or takes it
// off again. Nothing here may fail an ask: problems are only logged.
func (w *Watchlists) Push(ctx context.Context, add bool, askID int64, users []int64) {
	for _, u := range users {
		var err error
		if add {
			err = w.pushAdd(ctx, askID, u)
		} else {
			err = w.pushRemove(ctx, askID, u)
		}
		if err != nil {
			log.Printf("plex watchlist: ask %d, user %d: %v", askID, u, err)
		}
	}
}

func (w *Watchlists) pushAdd(ctx context.Context, askID, userID int64) error {
	db := w.Asks.Store.Read()
	set, err := ReadSettings(ctx, db)
	if err != nil || !set.PlexWatchlistAdd {
		return err
	}
	var on bool
	if err := db.QueryRowContext(ctx, addOnSQL, userID).Scan(&on); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var n int
	if err := db.QueryRowContext(ctx, addHaveSQL, userID, askID).Scan(&n); err != nil || !on || n > 0 {
		return err
	}
	tok := w.tokenOf(ctx, userID)
	if tok == "" {
		return nil
	}
	var kind, name, ref, src string
	var year sql.NullInt64
	if err := db.QueryRowContext(ctx, addAskSQL, askID).Scan(&kind, &name, &year, &ref, &src); err != nil {
		return err
	}
	if kind != "movie" && kind != "show" {
		return nil
	}
	ids := map[string]string{}
	var more map[string]string
	_ = json.Unmarshal([]byte(src), &more)
	for k, v := range more {
		if v != "" {
			ids[strings.ToLower(k)] = v
		}
	}
	if k, v, ok := strings.Cut(ref, ":"); ok && ids[k] == "" {
		ids[k] = v
	}
	key, err := w.findKey(ctx, tok, kind, name, int(year.Int64), ids)
	if err != nil || key == "" {
		return err
	}
	// Already on their watchlist: it was not HolyArrs that put it there.
	have, err := w.fetchN(ctx, tok, 300)
	if err != nil {
		return err
	}
	for _, e := range have {
		if e.key == key {
			return nil
		}
	}
	if err := w.action(ctx, tok, "addToWatchlist", key); err != nil {
		return err
	}
	return w.Asks.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(addSaveSQL, userID, askID, key, database.FormatTime(w.Asks.now()))
		return err
	})
}

func (w *Watchlists) pushRemove(ctx context.Context, askID, userID int64) error {
	db := w.Asks.Store.Read()
	var key string
	if err := db.QueryRowContext(ctx, addHaveKeySQL, userID, askID).Scan(&key); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	var others int
	_ = db.QueryRowContext(ctx, addOthersSQL, userID, key, askID).Scan(&others)
	var sendErr error
	if others == 0 { // another ask of theirs still wants it there
		if tok := w.tokenOf(ctx, userID); tok != "" {
			sendErr = w.action(ctx, tok, "removeFromWatchlist", key)
		}
	}
	if err := w.Asks.Store.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(addDeleteSQL, userID, askID)
		return err
	}); err != nil {
		return err
	}
	return sendErr
}

// action asks Plex to add or remove one title on the signed-in person's watchlist.
func (w *Watchlists) action(ctx context.Context, tok, verb, key string) error {
	q := url.Values{"ratingKey": {key}}
	_, err := w.send(ctx, http.MethodPut, w.base()+"/actions/"+verb+"?"+q.Encode(), tok, nil, "application/json", w.base(), tok)
	return err
}

func (w *Watchlists) tokenOf(ctx context.Context, userID int64) string {
	if w.Token == nil {
		return ""
	}
	tok, _ := w.Token(ctx, userID)
	return tok
}

// findKey finds a title's Plex key: a search by name, kept only when a
// candidate shares an id (TMDB, TVDB or IMDb) with the ask.
func (w *Watchlists) findKey(ctx context.Context, tok, kind, name string, year int, ids map[string]string) (string, error) {
	if len(ids) == 0 || strings.TrimSpace(name) == "" {
		return "", nil
	}
	// Plex's search answers only with searchProviders=discover and
	// includeMetadata=1 (as python-plexapi's searchDiscover sends them).
	types := map[string]string{"movie": "movies", "show": "tv"}[kind]
	q := url.Values{"query": {name}, "limit": {"10"}, "searchTypes": {types},
		"searchProviders": {"discover"}, "includeMetadata": {"1"}, "includeGuids": {"1"}}
	var got struct {
		MediaContainer struct {
			Metadata      []plexMeta `json:"Metadata"`
			SearchResults []struct {
				SearchResult []struct {
					Metadata plexMeta `json:"Metadata"`
				} `json:"SearchResult"`
			} `json:"SearchResults"`
		} `json:"MediaContainer"`
	}
	if err := w.get(ctx, tok, "/library/search?"+q.Encode(), &got); err != nil {
		return "", err
	}
	ms := got.MediaContainer.Metadata
	for _, r := range got.MediaContainer.SearchResults {
		for _, x := range r.SearchResult {
			ms = append(ms, x.Metadata)
		}
	}
	tried := 0
	for _, e := range metaEntries(ms) {
		if e.kind != kind || year > 0 && e.year > 0 && (e.year < year-1 || e.year > year+1) {
			continue
		}
		if len(e.ids) == 0 {
			if tried++; tried > 3 {
				break
			}
			one, err := w.fetchOne(ctx, tok, e.key)
			if err != nil {
				return "", err
			}
			e.ids = one.ids
		}
		for k, v := range e.ids {
			if ids[k] == v {
				return e.key, nil
			}
		}
	}
	return "", nil
}
