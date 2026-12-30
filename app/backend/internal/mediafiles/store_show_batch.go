package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ShowSeasonRow is one season part row read for batched show summaries.
type ShowSeasonRow struct {
	ID           int64
	TitleID      int64
	Number       int
	Name         string
	OtherNames   []SeasonWord
	KeepUpToDate bool
	Dropped      bool
}

// ShowEpisodeRow is one episode and its main-version slot state for batched show summaries.
type ShowEpisodeRow struct {
	PartID       int64
	AirDate      sql.NullString
	AirDay       string
	KeepUpToDate bool
	SlotState    string
	HasFile      bool
	FileGone     bool
	LastReason   string
}

// ShowSeasonRows reads season parts for the given show title IDs in one query.
func ShowSeasonRows(ctx context.Context, db database.Lister, titleIDs []int64) ([]ShowSeasonRow, error) {
	if len(titleIDs) == 0 {
		return nil, nil
	}
	idsJSON, err := json.Marshal(titleIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id, title_id, number, name, other_names, keep_up_to_date, dropped_at
		FROM parts WHERE kind = 'season' AND title_id IN (SELECT value FROM json_each(?)) ORDER BY title_id, number`, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShowSeasonRow
	for rows.Next() {
		var r ShowSeasonRow
		var num sql.NullInt64
		var dropped sql.NullString
		var others string
		if err := rows.Scan(&r.ID, &r.TitleID, &num, &r.Name, &others, &r.KeepUpToDate, &dropped); err != nil {
			return nil, err
		}
		if num.Valid {
			r.Number = int(num.Int64)
		}
		r.Dropped = dropped.Valid
		_ = json.Unmarshal([]byte(others), &r.OtherNames)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Materialize the preferred version before joining episodes so a long-running
// show only sorts its versions once. A show without a version still has episodes.
const showEpisodeRowsSQL = `WITH main_versions AS MATERIALIZED (
	SELECT t.id AS title_id, (SELECT v.id FROM versions v WHERE v.title_id = t.id
		ORDER BY v.is_main DESC, v.id LIMIT 1) AS version_id
	FROM titles t WHERE t.id IN (SELECT value FROM json_each(?))
)
SELECT i.part_id, i.air_date, COALESCE(i.air_day, ''), i.keep_up_to_date,
	COALESCE(s.state, ''), COALESCE(f.state = 'present', 0), COALESCE(s.last_reason, ''),
	COALESCE(f.state = 'missing', 0)
FROM main_versions m
JOIN parts p ON p.title_id = m.title_id AND p.kind = 'season'
JOIN items i ON i.part_id = p.id
LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = m.version_id
LEFT JOIN files f ON f.id = s.file_id`

// ShowEpisodeRows reads episodes and their main-version slot states for the given show title IDs in one query.
func ShowEpisodeRows(ctx context.Context, db database.Lister, titleIDs []int64) ([]ShowEpisodeRow, error) {
	if len(titleIDs) == 0 {
		return nil, nil
	}
	idsJSON, err := json.Marshal(titleIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, showEpisodeRowsSQL, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShowEpisodeRow
	for rows.Next() {
		var r ShowEpisodeRow
		if err := rows.Scan(&r.PartID, &r.AirDate, &r.AirDay, &r.KeepUpToDate, &r.SlotState, &r.HasFile, &r.LastReason, &r.FileGone); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ShowLastAired reads the newest aired episode date per show for the given title IDs in one query.
func ShowLastAired(ctx context.Context, db database.Lister, titleIDs []int64, now time.Time) (map[int64]*time.Time, error) {
	out := map[int64]*time.Time{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	idsJSON, err := json.Marshal(titleIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT title_id, max(air_date) FROM items
		WHERE title_id IN (SELECT value FROM json_each(?)) AND kind = 'episode' AND air_date IS NOT NULL AND air_date <= ?
		GROUP BY title_id`, string(idsJSON), database.FormatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var titleID int64
		var raw sql.NullString
		if err := rows.Scan(&titleID, &raw); err != nil {
			return nil, err
		}
		if raw.Valid && raw.String != "" {
			if parsed, err := time.Parse(database.TimeLayout, raw.String); err == nil {
				out[titleID] = &parsed
			}
		}
	}
	return out, rows.Err()
}
