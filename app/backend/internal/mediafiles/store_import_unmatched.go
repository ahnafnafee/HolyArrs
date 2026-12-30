package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
)

// UnmatchedWaiting lists, per download, the videos any import of it left
// alone because no episode of the show fits them (a pack with more episodes
// than the show lists, #2571), minus those a later import placed by hand.
// Cleanup keeps such a download: it holds the only copy of those files.
// Downloads with none are left out.
func UnmatchedWaiting(ctx context.Context, db *sql.DB, downloadIDs []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(downloadIDs) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT i.download_id, json_extract(st.value, '$.source_file')
		FROM imports i, json_each(i.plan) st
		WHERE i.download_id IN (SELECT value FROM json_each(?1))
		AND json_extract(st.value, '$.unmatched') = 1
		AND NOT EXISTS (SELECT 1 FROM imports j, json_each(j.result) r WHERE j.id > i.id
			AND json_extract(r.value, '$.source_file') = json_extract(st.value, '$.source_file')
			AND json_extract(r.value, '$.outcome') = 'placed')
		ORDER BY 1, 2`, slotList(downloadIDs))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var src string
		if err := rows.Scan(&id, &src); err != nil {
			return out, err
		}
		out[id] = append(out[id], filepath.Base(src))
	}
	return out, rows.Err()
}

// PlacedSince lists which of the files at paths an import from firstImport on
// placed, one by hand too.
func PlacedSince(ctx context.Context, db *sql.DB, firstImport int64, paths []string) (map[string]bool, error) {
	list, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT json_extract(r.value, '$.source_file') FROM imports i, json_each(i.result) r
		WHERE i.id >= ? AND json_extract(r.value, '$.outcome') = 'placed'
		AND json_extract(r.value, '$.source_file') IN (SELECT value FROM json_each(?))`, firstImport, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

// DownloadsOfFiles lists the downloads whose import planned one of the files
// at paths. A path that several downloads used counts for the newest only.
func DownloadsOfFiles(ctx context.Context, db *sql.DB, paths []string) ([]int64, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	list, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT download_id FROM (
		SELECT i.download_id, max(i.id) FROM imports i, json_each(i.plan) st
		WHERE i.download_id IS NOT NULL AND json_extract(st.value, '$.source_file') IN (SELECT value FROM json_each(?))
		GROUP BY json_extract(st.value, '$.source_file'))
		ORDER BY 1`, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PlacedSources lists the files of a download that its imports placed.
func PlacedSources(ctx context.Context, db *sql.DB, downloadID int64) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT json_extract(r.value, '$.source_file') FROM imports i, json_each(i.result) r
		WHERE i.download_id = ? AND json_extract(r.value, '$.outcome') = 'placed' AND json_extract(r.value, '$.source_file') IS NOT NULL`, downloadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var src string
		if err := rows.Scan(&src); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}
