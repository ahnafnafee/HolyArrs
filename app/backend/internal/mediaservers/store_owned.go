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
		_, err := tx.Exec("DELETE FROM media_server_owned WHERE media_server_id = ?", id)
		return err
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
	refs := []string{}
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if v := strings.TrimSpace(ids[k]); v != "" {
			refs = append(refs, k+":"+v)
		}
	}
	if len(refs) == 0 || (kind != "movie" && kind != "show") {
		return nil, nil
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT s.name FROM media_servers s WHERE s.enabled = 1 AND EXISTS (
		SELECT 1 FROM media_server_owned o WHERE o.media_server_id = s.id AND o.kind = ? AND o.ref IN (SELECT value FROM json_each(?)))
		ORDER BY s.id`, kind, string(b))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
