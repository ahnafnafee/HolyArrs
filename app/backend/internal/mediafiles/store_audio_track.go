package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// OriginalLanguages is the original language of each Version's title in a
// Library folder, for the ones that have one.
func OriginalLanguages(ctx context.Context, q database.Lister, folderID int64) (map[int64]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT v.id, t.original_language FROM versions v JOIN titles t ON t.id = v.title_id
		WHERE v.library_folder_id = ? AND COALESCE(t.original_language, '') != ''`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var l string
		if err := rows.Scan(&id, &l); err != nil {
			return nil, err
		}
		out[id] = l
	}
	return out, rows.Err()
}

// OriginalLanguageOf is the original language of a Version's title; "" when
// not known.
func OriginalLanguageOf(ctx context.Context, q database.Querier, versionID int64) string {
	var l string
	_ = q.QueryRowContext(ctx, `SELECT COALESCE(t.original_language, '') FROM versions v JOIN titles t ON t.id = v.title_id WHERE v.id = ?`, versionID).Scan(&l)
	return l
}

// RepickMainAudioTx picks the main audio track of a title's files again,
// after a refresh changed its original language: the choice depends on it,
// and an unchanged file is not read again.
func RepickMainAudioTx(ctx context.Context, tx *sql.Tx, t Title, now time.Time, by database.Actor) error {
	files, err := database.Select[File](ctx, tx, "files", "version_id IN (SELECT id FROM versions WHERE title_id = ?) ORDER BY id", t.ID)
	if err != nil {
		return err
	}
	for _, f := range files {
		codec, channels := f.MediaInfo["audio_codec"], f.MediaInfo["audio_channels"]
		SetMainAudio(f.MediaInfo, t.Original())
		if f.MediaInfo["audio_codec"] == codec && f.MediaInfo["audio_channels"] == channels {
			continue
		}
		raw, err := json.Marshal(f.MediaInfo)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE files SET media_info = json(?), updated_at = ?, updated_by = ? WHERE id = ?",
			string(raw), database.FormatTime(now), actorJSON(by), f.ID); err != nil {
			return err
		}
	}
	return nil
}
