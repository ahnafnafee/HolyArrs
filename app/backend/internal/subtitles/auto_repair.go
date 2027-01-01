package subtitles

import (
	"bytes"
	"context"
	"database/sql"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/subtext"
)

func (s *Service) repairSaved(ctx context.Context, set Settings, by domain.Actor) {
	if os.Getenv("HOLYARRS_SUBTITLE_AUTO_REPAIR") != "1" || os.Getenv("HOLYARRS_SUBTITLE_SYNC_BIN") == "" {
		return
	}
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT s.id FROM subtitles s JOIN files f ON f.id=s.file_id
        WHERE s.place='beside' AND s.origin IN ('fetched', 'found') AND s.state='present' AND NOT s.forced
        AND f.state='present' AND f.role='main' AND lower(s.relative_path) LIKE '%.srt'
        AND COALESCE(json_extract(s.sync, '$.method'), '') IN ('', 'audio', 'auto_repair')
        AND json_type(s.sync, '$.piecewise_checked') IS NULL
        ORDER BY s.id LIMIT 4`)
	if err != nil {
		log.Printf("subtitle repair list: %v", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if err := s.repairSavedOne(ctx, id, set, by); err != nil {
			log.Printf("subtitle repair %d: %v", id, err)
		}
		if err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE subtitles SET sync=json_set(COALESCE(sync, '{}'), '$.piecewise_checked', ?) WHERE id=? AND state='present'`, now().UTC().Format(time.RFC3339), id)
			return err
		}); err != nil {
			log.Printf("subtitle repair checkpoint %d: %v", id, err)
		}
	}
}

func (s *Service) repairSavedOne(ctx context.Context, id int64, set Settings, by domain.Actor) error {
	row, fc, err := s.besideRow(ctx, id)
	if err != nil {
		return err
	}
	rel := *row.RelativePath
	full := filepath.Join(fc.lib, filepath.FromSlash(rel))
	if !strings.EqualFold(path.Ext(rel), ".srt") || !importer.InsideReal(fc.lib, full) {
		return nil
	}
	fi, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > subtext.MaxText {
		return nil
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return err
	}
	text, err := subtext.CleanFor(raw, subtext.SRT, row.Language)
	if err != nil {
		return err
	}
	output, aligned := alignSubtitleToAudio(ctx, fc, text, subtext.SRT)
	output, cleanup := cleanForSave(set, &row, output, subtext.SRT)
	if !aligned && cleanup == nil {
		return nil
	}
	current, err := os.ReadFile(full)
	if err != nil || !bytes.Equal(raw, current) {
		return err
	}
	next := row
	next.ID = 0
	if next.Sync == nil {
		next.Sync = map[string]any{}
	}
	next.Sync["method"] = "audio_piecewise"
	next.Sync["piecewise_checked"] = now().UTC().Format(time.RFC3339)
	_, err = s.writeAt(ctx, fc, &next, output, rel, &row, by)
	return err
}
