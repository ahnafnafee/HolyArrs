package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// placedBy names the imports that placed a file at a path, newest first.
const placedBy = `SELECT i.id, i.download_id FROM imports i
	WHERE i.download_id IS NOT NULL AND i.state IN ('done', 'partly_done')
	AND EXISTS (SELECT 1 FROM json_each(i.plan) s WHERE json_extract(s.value, '$.target_path') IN (?, ?))
	ORDER BY i.id DESC LIMIT 1`

// ImportPlacedAt returns the newest finished import that placed a file at
// path, and its download; none gives zeros.
func ImportPlacedAt(ctx context.Context, q database.Querier, path string) (importID, downloadID int64, err error) {
	err = q.QueryRowContext(ctx, placedBy, path, filepath.ToSlash(path)).Scan(&importID, &downloadID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return importID, downloadID, err
}

// ImportTargets lists the paths the finished imports of a download placed files at.
func ImportTargets(ctx context.Context, q database.Lister, downloadID int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT json_extract(s.value, '$.target_path') FROM imports i, json_each(i.plan) s
		WHERE i.download_id = ? AND i.state IN ('done', 'partly_done')`, downloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p sql.NullString
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if p.Valid && p.String != "" {
			paths = append(paths, p.String)
		}
	}
	return paths, rows.Err()
}
