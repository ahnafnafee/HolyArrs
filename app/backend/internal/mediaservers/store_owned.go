package mediaservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ownedKey starts the settings (in the links group) that keep, per media
// server id, the libraries the owner counts as owned (their keys joined by
// newlines). ownedReadKey starts the ones that keep when each server's
// owned titles were last read whole.
const (
	ownedKey     = "owned_libraries:"
	ownedReadKey = "owned_read:"
)

// ownedLibraries are the keys of the server's libraries counted as owned.
func ownedLibraries(ctx context.Context, q database.Querier, id int64) []string {
	v := database.SettingOr(ctx, q, watchGroup, ownedKey+strconv.FormatInt(id, 10), "")
	if v == "" {
		return nil
	}
	return strings.Split(v, "\n")
}

// saveOwnedLibraries keeps the server's owned libraries. With none left its
// owned titles go at once, so switching the last one off needs no read.
func saveOwnedLibraries(ctx context.Context, s *database.Store, id int64, keys []string, by domain.Actor) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		sid := strconv.FormatInt(id, 10)
		if err := database.PutSetting(tx, watchGroup, ownedKey+sid, strings.Join(keys, "\n"), by, time.Now().UTC()); err != nil {
			return err
		}
		if len(keys) > 0 {
			return nil
		}
		if err := database.PutSetting(tx, watchGroup, ownedReadKey+sid, "", by, time.Now().UTC()); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM media_server_owned WHERE media_server_id = ?", id); err != nil {
			return err
		}
		return mediafiles.ReplaceServerCopies(tx, id, nil)
	})
}

// ownedRow is one id of one owned movie or show; the map it keys holds
// the server's own id for the item.
type ownedRow struct {
	kind, ref string
}

// replaceOwned keeps one server's whole pass of owned titles, unless its
// owned libraries were all switched off while the pass ran.
func replaceOwned(ctx context.Context, s *database.Store, serverID int64, rows map[ownedRow]string, at time.Time) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if len(ownedLibraries(ctx, tx, serverID)) == 0 {
			return nil
		}
		if _, err := tx.Exec("DELETE FROM media_server_owned WHERE media_server_id = ?", serverID); err != nil {
			return err
		}
		st, err := tx.Prepare("INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (?, ?, ?, ?, ?)")
		if err != nil {
			return err
		}
		defer st.Close()
		readAt := database.FormatTime(at)
		for r, item := range rows {
			if _, err := st.Exec(serverID, r.kind, r.ref, item, readAt); err != nil {
				return err
			}
		}
		return database.PutSetting(tx, watchGroup, ownedReadKey+strconv.FormatInt(serverID, 10), readAt, domain.System, at)
	})
}

// OwnedSummary is what one server's last owned read found.
type OwnedSummary struct {
	Movies int        `json:"movies"`
	Shows  int        `json:"shows"`
	ReadAt *time.Time `json:"read_at,omitempty"`
}

// ownedSummary counts the server's owned movies and shows, each item once.
func ownedSummary(ctx context.Context, q database.Querier, serverID int64) (OwnedSummary, error) {
	var out OwnedSummary
	err := q.QueryRowContext(ctx, `SELECT
		count(DISTINCT CASE WHEN kind = 'movie' THEN item END),
		count(DISTINCT CASE WHEN kind = 'show' THEN item END)
		FROM media_server_owned WHERE media_server_id = ?`, serverID).Scan(&out.Movies, &out.Shows)
	if err != nil {
		return out, err
	}
	if v := database.SettingOr(ctx, q, watchGroup, ownedReadKey+strconv.FormatInt(serverID, 10), ""); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			out.ReadAt = &t
		}
	}
	return out, nil
}

// OwnedOn names the switched-on media servers that hold the movie or show
// with any of ids (tmdb, tvdb, imdb) in a library counted as owned, oldest
// server first. Empty when none does.
func OwnedOn(ctx context.Context, q database.Lister, kind string, ids map[string]string) ([]string, error) {
	on, err := OwnedOnEach(ctx, q, []OwnedTitle{{Kind: kind, IDs: ids}})
	if err != nil {
		return nil, err
	}
	return on[0], nil
}

// OwnedTitle is a movie or show to look for, by its ids.
type OwnedTitle struct {
	Kind string
	IDs  map[string]string
}

// refs are the title's ids as media_server_owned stores them.
func (t OwnedTitle) refs() []string {
	refs := []string{}
	if t.Kind != "movie" && t.Kind != "show" {
		return refs
	}
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if v := strings.TrimSpace(t.IDs[k]); v != "" {
			refs = append(refs, k+":"+v)
		}
	}
	return refs
}

// OwnedOnEach is OwnedOn for a list of titles, in one read: one answer per
// title, in the same order.
func OwnedOnEach(ctx context.Context, q database.Lister, titles []OwnedTitle) ([][]string, error) {
	out := make([][]string, len(titles))
	type key struct{ kind, ref string }
	asked := map[key][]int{}
	refs := []string{}
	for i, t := range titles {
		for _, ref := range t.refs() {
			k := key{t.Kind, ref}
			asked[k] = append(asked[k], i)
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return out, nil
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, ownedOnEachSQL, string(b))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// The rows come server by server, so a title found by two of its ids on
	// one server has that server as its last one already.
	last := make([]int64, len(titles))
	for rows.Next() {
		var server int64
		var name string
		var k key
		if err := rows.Scan(&server, &name, &k.kind, &k.ref); err != nil {
			return nil, err
		}
		for _, i := range asked[k] {
			if last[i] != server {
				last[i] = server
				out[i] = append(out[i], name)
			}
		}
	}
	return out, rows.Err()
}

const ownedOnEachSQL = `SELECT s.id, s.name, o.kind, o.ref FROM media_server_owned o JOIN media_servers s ON s.id = o.media_server_id
	WHERE s.enabled = 1 AND o.kind IN ('movie', 'show') AND o.ref IN (SELECT value FROM json_each(?)) ORDER BY s.id`
