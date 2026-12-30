package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Plex watch history is read whole once a day; the reads between ask only for
// the plays since the newest one seen, and add them to what is kept. The
// whole read catches deleted plays and plays that arrived late.

// watchMarkKey starts the settings that keep, per Plex server, how far its
// history was read.
const watchMarkKey = "watch_mark:"

var (
	historyWhole = 24 * time.Hour
	// historySoon is how soon new Library titles may ask for a whole read, to
	// pick up what was watched before they were added.
	historySoon = 3 * time.Hour
	// historyOverlap is how far before the newest play a read starts again.
	historyOverlap = int64(3600)
)

// watchMark is how far one server's history was read.
type watchMark struct {
	Source string           `json:"source"` // address, token and picked libraries
	Titles int              `json:"titles"` // Library ids at the last whole read
	Whole  time.Time        `json:"whole"`
	At     int64            `json:"at"`   // the newest play seen
	Seen   map[string]int64 `json:"seen"` // the plays of the overlap, with when
}

// plexPlay is one play in the server's history of every account.
type plexPlay struct {
	id, typ, ratingKey, show, account string
	season, episode                   int
	at                                int64
}

// plexPlays reads the history of every account, newest first, back to since
// (0: all of it).
func (l *Linker) plexPlays(ctx context.Context, m domain.MediaServer, since int64) ([]plexPlay, error) {
	path := "/" + plexHistoryPath + "?sort=viewedAt:desc"
	if since > 0 {
		path += "&viewedAt%3E=" + strconv.FormatInt(since, 10)
	}
	var out []plexPlay
	seen := map[string]bool{} // a new play moves the pages along
	for start := 0; ; start += watchPage {
		b, err := l.do(ctx, m, http.MethodGet, path+plexRange(start), nil)
		if err != nil {
			return nil, err
		}
		var mc struct {
			Videos []struct {
				HistoryKey string `xml:"historyKey,attr"`
				Type       string `xml:"type,attr"`
				RatingKey  string `xml:"ratingKey,attr"`
				Key        string `xml:"key,attr"`
				Show       string `xml:"grandparentKey,attr"`
				Season     string `xml:"parentIndex,attr"`
				Episode    string `xml:"index,attr"`
				Account    string `xml:"accountID,attr"`
				ViewedAt   int64  `xml:"viewedAt,attr"`
			} `xml:"Video"`
			// Plex counts music and other non-video entries towards the page size.
			Other []struct {
				ViewedAt int64 `xml:"viewedAt,attr"`
			} `xml:",any"`
		}
		if err := outbound.UnmarshalXML(b, &mc); err != nil {
			return nil, errors.New("the server's answer was not a Plex watch history")
		}
		older := false
		for _, o := range mc.Other {
			if o.ViewedAt < since {
				older = true // music past the cutoff ends the read too
			}
		}
		for _, v := range mc.Videos {
			if v.ViewedAt < since {
				older = true // a server that ignores the filter
				continue
			}
			p := plexPlay{id: v.HistoryKey, typ: v.Type, ratingKey: v.RatingKey, account: v.Account, at: v.ViewedAt,
				show: strings.TrimPrefix(v.Show, "/library/metadata/")}
			if p.ratingKey == "" {
				p.ratingKey = strings.TrimPrefix(v.Key, "/library/metadata/")
			}
			var err1, err2 error
			p.season, err1 = strconv.Atoi(v.Season)
			p.episode, err2 = strconv.Atoi(v.Episode)
			if p.typ == "episode" && (err1 != nil || err2 != nil) {
				p.typ = ""
			}
			if p.id == "" && p.at > 0 {
				p.id = p.account + "|" + p.ratingKey + "|" + strconv.FormatInt(p.at, 10)
			}
			if p.id != "" {
				if seen[p.id] {
					continue
				}
				seen[p.id] = true
			}
			out = append(out, p)
		}
		if older || len(mc.Videos)+len(mc.Other) < watchPage {
			return out, nil
		}
	}
}

// readPlexWatch brings one Plex server's watch_state up to date.
func (l *Linker) readPlexWatch(ctx context.Context, m domain.MediaServer, keys map[string]int64) error {
	id := strconv.FormatInt(m.ID, 10)
	source := m.URL + "\n" + strings.Join(pickedLibraries(ctx, l.Store.Read(), m.ID), ",")
	if m.TokenSecretID != nil {
		source += "\n" + strconv.FormatInt(*m.TokenSecretID, 10)
	}
	var mark watchMark
	_ = json.Unmarshal([]byte(database.SettingOr(ctx, l.Store.Read(), watchGroup, watchMarkKey+id, "")), &mark)
	now := time.Now().UTC()
	whole := mark.Source != source || now.Sub(mark.Whole) >= historyWhole ||
		(len(keys) > mark.Titles && now.Sub(mark.Whole) >= historySoon)
	var since int64
	if !whole {
		since = max(mark.At-historyOverlap, 0)
	}
	plays, err := l.plexPlays(ctx, m, since)
	if err != nil {
		return err
	}
	if whole {
		mark = watchMark{Source: source, Titles: len(keys), Whole: now}
	}
	was := mark.Seen
	var fresh []plexPlay
	for _, p := range plays {
		if _, ok := was[p.id]; !ok {
			fresh = append(fresh, p)
		}
		mark.At = max(mark.At, p.at)
	}
	mark.Seen = map[string]int64{}
	keep := func(id string, at int64) {
		if id != "" && at >= mark.At-historyOverlap {
			mark.Seen[id] = at
		}
	}
	for k, at := range was {
		keep(k, at)
	}
	for _, p := range plays {
		keep(p.id, p.at)
	}
	pass := newWatchPass()
	if whole || len(fresh) > 0 {
		if err := l.plexPass(ctx, m, keys, fresh, pass); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(mark)
	if err != nil {
		return err
	}
	return l.Store.Write(ctx, func(tx *sql.Tx) error {
		if !keepWatchTx(ctx, tx) {
			return nil
		}
		if err := database.PutSetting(tx, watchGroup, watchMarkKey+id, string(raw), domain.System, now); err != nil {
			return err
		}
		if whole {
			return replaceWatchRows(tx, m.ID, pass.list(), now)
		}
		return addWatchRows(tx, m.ID, pass.list(), now)
	})
}

// plexPass adds plays to pass for the accounts and Library titles they are
// of. The libraries are read only now, when there is something to match.
func (l *Linker) plexPass(ctx context.Context, m domain.MediaServer, keys map[string]int64, plays []plexPlay, pass *watchPass) error {
	b, err := l.do(ctx, m, http.MethodGet, "/accounts", nil)
	if err != nil {
		return err
	}
	var ac struct {
		Accounts []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"name,attr"`
		} `xml:"Account"`
	}
	if err := outbound.UnmarshalXML(b, &ac); err != nil {
		return errors.New("the server's answer was not a Plex account list")
	}
	for _, a := range ac.Accounts {
		pass.names[a.ID] = a.Name
	}
	movies, shows, err := l.plexTitleKeys(ctx, m, keys)
	if err != nil {
		return err
	}
	for _, p := range plays {
		var at *time.Time
		if p.at > 0 {
			t := time.Unix(p.at, 0).UTC()
			at = &t
		}
		switch {
		case p.account == "":
		case p.typ == "movie" && movies[p.ratingKey] != 0:
			pass.add(p.account, movies[p.ratingKey], 0, 0, 1, at)
		case p.typ == "episode" && shows[p.show] != 0 && p.episode > 0:
			pass.add(p.account, shows[p.show], p.season, p.episode, 1, at)
		}
	}
	return nil
}
