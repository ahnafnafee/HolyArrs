package mediaservers

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// ForgetMatchTx deletes what media servers and watch history said about a
// title that becomes another movie, show or artist: plays, watched marks,
// cleanup marks, labels, favourites and pictures. Watch history is read
// whole again, so the new one's earlier plays are found.
func ForgetMatchTx(ctx context.Context, tx *sql.Tx, titleID int64) error {
	for _, table := range []string{"media_artwork", "media_favourites", "watch_state", "trakt_watch_state",
		"simkl_watch_state", "watched_local", "cleanup_marks", "cleanup_episode_marks", "server_upgrades"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE title_id = ?", titleID); err != nil {
			return err
		}
	}
	// The leaving-soon rows stay: the next clean-up reads them to take off
	// what HolyArrs put on the server.
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_labels WHERE title_id = ? AND label != ? AND instr(label, ?) != 1", titleID, leavingLabel, leavingItem); err != nil {
		return err
	}
	if err := raiseMatchGen(ctx, tx); err != nil {
		return err
	}
	var marks []string
	if err := database.EachSetting(ctx, tx, watchGroup, func(k, v string) {
		if v != "" && (strings.HasPrefix(k, watchMarkKey) || k == simklSeenKey) {
			marks = append(marks, k)
		}
	}); err != nil {
		return err
	}
	for _, k := range marks {
		if err := database.PutSetting(tx, watchGroup, k, "", domain.System, time.Now().UTC()); err != nil {
			return err
		}
	}
	return nil
}

// matchGenKey counts changed matches, and servers moved or removed. A
// watch-history read knows titles by the ids they had when it began; one that
// began before a change saves nothing.
const matchGenKey = "match_changes"

type matchGenCtx struct{}

func raiseMatchGen(ctx context.Context, tx *sql.Tx) error {
	n, _ := strconv.Atoi(database.SettingOr(ctx, tx, watchGroup, matchGenKey, "0"))
	return database.PutSetting(tx, watchGroup, matchGenKey, strconv.Itoa(n+1), domain.System, time.Now().UTC())
}

// withMatchGen notes, before titles are read, how many matches were changed.
func withMatchGen(ctx context.Context, q database.Querier) context.Context {
	return context.WithValue(ctx, matchGenCtx{}, database.SettingOr(ctx, q, watchGroup, matchGenKey, "0"))
}

// keepWatchTx says whether what a watch-history read found may be saved:
// watch history is on, and no match was changed since the read began.
func keepWatchTx(ctx context.Context, tx *sql.Tx) bool {
	if !WatchHistoryOn(ctx, tx) {
		return false
	}
	gen, noted := ctx.Value(matchGenCtx{}).(string)
	return !noted || gen == database.SettingOr(ctx, tx, watchGroup, matchGenKey, "0")
}
