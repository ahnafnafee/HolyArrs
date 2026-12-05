package mediafiles

import (
	"context"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

type libraryStatFile struct {
	ID      int64  `json:"id"`
	TitleID int64  `json:"title_id"`
	Title   string `json:"title"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
}

type libraryStatFilePage struct {
	Files []libraryStatFile `json:"files"`
	Next  int64             `json:"next,omitempty"`
}

func libraryStatFiles(ctx context.Context, s *database.Store, kind string, fact statFact, value string, after int64) (libraryStatFilePage, error) {
	const pageSize = 50
	page := libraryStatFilePage{Files: []libraryStatFile{}}
	rows, err := s.Read().QueryContext(ctx, `SELECT f.id, t.id, t.name, f.size, lf.path, f.relative_path,
		coalesce(json_extract(f.media_info, '$.inspection_status', ?), '[]'),
		coalesce(json_extract(f.quality, '$.source'), '')`+statsFrom+`
		JOIN library_folders lf ON lf.id = v.library_folder_id`+statsWhere+`
		AND t.kind = ? AND f.id > ?
		ORDER BY f.id`, "$."+fact.key, kind, after)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var file libraryStatFile
		var root, rel, raw, ext string
		if err := rows.Scan(&file.ID, &file.TitleID, &file.Title, &file.Size, &root, &rel, &raw, &ext); err != nil {
			return page, err
		}
		facts := decodeStatFacts(raw, 2)
		if fact.bucket(kind, factText(facts[0]), ext, factText(facts[1])) != value {
			continue
		}
		if len(page.Files) == pageSize {
			page.Next = page.Files[pageSize-1].ID
			break
		}
		file.Path = filepath.Join(root, filepath.FromSlash(rel))
		page.Files = append(page.Files, file)
	}
	return page, rows.Err()
}
