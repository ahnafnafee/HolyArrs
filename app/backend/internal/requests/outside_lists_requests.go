package requests

// A list set to make Requests asks for its entries as the person who saved
// it, through the normal ask path, so their approval rules apply.

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// errNoAsker says nobody is left to make a list's Requests as.
var errNoAsker = errors.New("the person who saved this list may not make Requests; open the list and save it again")

// errRequestsOff means the Requests part is off, so nobody would see them.
var errRequestsOff = errors.New("Requests are turned off; turn them on, or set this list to add to the Library")

// asker is who a list's Requests are made as: the person who last saved it,
// or the owner when something else saved it.
func (s *OutsideLists) asker(ctx context.Context, l domain.OutsideList) (*Person, error) {
	db := s.Store.Read()
	var u domain.User
	err := database.ErrNotFound
	if l.UpdatedBy.Kind == "user" {
		err = database.Get(ctx, db, "users", l.UpdatedBy.ID, &u)
	} else {
		var owners []domain.User
		owners, err = database.Select[domain.User](ctx, db, "users", "role = 'owner' ORDER BY id")
		if err == nil && len(owners) == 0 {
			err = database.ErrNotFound
		} else if err == nil {
			u = owners[0]
		}
	}
	if errors.Is(err, database.ErrNotFound) || (err == nil && u.State != "active") {
		return nil, errNoAsker
	}
	if err != nil {
		return nil, err
	}
	p := personOf(u.ID, u.Name, u.Role, u.Perms, u.MaxRating)
	if p == nil {
		return nil, errNoAsker
	}
	return p, nil
}

// requestEntry is addOne and addShow for a list that makes Requests.
func (s *OutsideLists) requestEntry(p Person) func(context.Context, domain.OutsideList, entry, domain.Actor) (string, string, error) {
	return func(ctx context.Context, l domain.OutsideList, e entry, _ domain.Actor) (string, string, error) {
		outcome, err := s.request(ctx, p, l, e)
		return outcome, e.name, err
	}
}

// request asks for one list entry unless this list asked for it before,
// someone ever asked for it, or the Library or a media server has it.
func (s *OutsideLists) request(ctx context.Context, p Person, l domain.OutsideList, e entry) (string, error) {
	ids := map[string]string{}
	for k, v := range map[string]string{"tmdb": e.tmdb, "tvdb": e.tvdb, "imdb": e.imdb} {
		if v != "" {
			ids[k] = v
		}
	}
	if len(ids) == 0 {
		return "skipped", nil
	}
	kind := "movie"
	if l.TitleKind == "show" {
		kind = "show"
	}
	db := s.Store.Read()
	for k, v := range ids {
		var n int
		if err := db.QueryRowContext(ctx, listAskedSQL, l.ID, kind+":"+k+":"+v).Scan(&n); err != nil || n > 0 {
			return outcomeOr("already", err)
		}
	}
	if kind == "movie" && ids["tmdb"] == "" {
		m, err := s.Metadata.Movie(ctx, "imdb:"+e.imdb)
		if err != nil {
			return "failed", err
		}
		if ids["tmdb"] = m.IDs["tmdb"]; ids["tmdb"] == "" {
			return "skipped", nil
		}
	}
	// A turned down ask, or anyone's ask still on record, is not made again.
	var or []string
	args := []any{kind}
	for k, v := range ids {
		or = append(or, "json_extract(source_ids, '$."+k+"') = ?")
		args = append(args, v)
	}
	// Older rows may hold the TMDB number only in their own column.
	if ids["tmdb"] != "" {
		or = append(or, "tmdb_id = ?")
		args = append(args, ids["tmdb"])
	}
	var n int
	if err := db.QueryRowContext(ctx, anyAskSQL+strings.Join(or, " OR ")+")", args...).Scan(&n); err != nil {
		return "failed", err
	}
	if n > 0 {
		return outcomeOr("already", s.rememberAsked(ctx, l.ID, kind, ids))
	}
	var id int64
	var on bool
	var err error
	if kind == "show" {
		if id, err = library.ShowByIDs(ctx, db, ids); err == nil && id == 0 {
			on, err = library.ShowOnNeverAdd(ctx, db, ids)
		}
	} else {
		if id, err = library.TitleByTMDB(ctx, db, ids["tmdb"]); err == nil && id == 0 {
			on, err = library.OnNeverAdd(ctx, db, ids["tmdb"])
		}
	}
	switch {
	case err != nil:
		return "failed", err
	case id != 0:
		return "already", nil
	case on:
		return "never_add", nil
	}
	if owned, err := ownedSkip(ctx, db, kind, ids); err != nil || owned {
		out, _, err := outcomeOf(owned, err)
		return out, err
	}
	if p.Qualities == nil {
		if err := loadPersonQualities(ctx, db, &p); err != nil {
			return "failed", err
		}
	}
	var r Result
	asks := s.Asks()
	standard := p.mayPick(kind, QualityStandard)
	if kind == "movie" {
		if standard {
			r, err = asks.Ask(ctx, p, ids["tmdb"])
		} else {
			r, err = asks.AskQuality(ctx, p, ids["tmdb"], "")
		}
	} else {
		var ref string
		for _, k := range []string{"tvdb", "tmdb", "imdb"} {
			if ids[k] != "" {
				ref = k + ":" + ids[k]
				break
			}
		}
		if standard {
			r, err = asks.AskShow(ctx, p, ref, nil)
		} else {
			r, err = asks.AskShowQuality(ctx, p, ref, nil, nil, false, "")
		}
	}
	var in *InLibraryError
	switch {
	case errors.As(err, &in):
		if in.Server != "" {
			return "owned", nil
		}
		return "already", nil
	case errors.Is(err, library.ErrNeverAdd), errors.Is(err, shows.ErrShowNeverAdd):
		return "never_add", nil
	case err != nil:
		return "failed", err
	}
	asks.changed(ctx, r.Ask.ID)
	return outcomeOr("requested", s.rememberAsked(ctx, l.ID, kind, ids))
}

// skipRequested wraps a Library add so an entry this list once made a
// Request for is left to that Request: switching the list back to adding
// never brings in a title someone turned down.
func (s *OutsideLists) skipRequested(add func(context.Context, domain.OutsideList, entry, domain.Actor) (string, string, error)) func(context.Context, domain.OutsideList, entry, domain.Actor) (string, string, error) {
	return func(ctx context.Context, l domain.OutsideList, e entry, by domain.Actor) (string, string, error) {
		kind := "movie"
		if l.TitleKind == "show" {
			kind = "show"
		}
		db := s.Store.Read()
		for k, v := range map[string]string{"tmdb": e.tmdb, "tvdb": e.tvdb, "imdb": e.imdb} {
			if v == "" {
				continue
			}
			var n int
			if err := db.QueryRowContext(ctx, listAskedSQL, l.ID, kind+":"+k+":"+v).Scan(&n); err != nil {
				return "failed", e.name, err
			}
			if n > 0 {
				return "already", e.name, nil
			}
		}
		return add(ctx, l, e, by)
	}
}

// outcomeOr is outcome, or "failed" with err when there is one.
func outcomeOr(outcome string, err error) (string, error) {
	if err != nil {
		return "failed", err
	}
	return outcome, nil
}

// rememberAsked notes that the list's entry with ids needs no more asking.
func (s *OutsideLists) rememberAsked(ctx context.Context, listID int64, kind string, ids map[string]string) error {
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		for k, v := range ids {
			if _, err := tx.Exec(rememberAskedSQL, listID, kind+":"+k+":"+v); err != nil {
				return err
			}
		}
		return nil
	})
}
