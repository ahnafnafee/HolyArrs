package mediafiles

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// MovieGridSlot contains the slot facts used to filter and order Movies.
type MovieGridSlot struct {
	TitleID, VersionID, FolderID, DownloadID int64
	State, FileState                         string
	Resolution                               int
	Runtime                                  any
}

// MovieGridSlots includes a version without a slot so folder counts still include it.
func MovieGridSlots(ctx context.Context, db database.Lister) ([]MovieGridSlot, error) {
	rows, err := db.QueryContext(ctx, `SELECT v.title_id,v.id,v.library_folder_id,coalesce(s.state,''),coalesce(s.active_download_id,0),coalesce(f.state,''),
	 CASE WHEN json_valid(f.quality) THEN coalesce(CAST(json_extract(f.quality,'$.resolution') AS INTEGER),0) ELSE 0 END,
	 CASE WHEN json_valid(f.media_info) THEN json_extract(f.media_info,'$.runtime_seconds') END
	 FROM titles t JOIN versions v ON v.title_id=t.id
	 LEFT JOIN slots s ON s.version_id=v.id LEFT JOIN files f ON f.id=s.file_id
	 WHERE t.kind='movie' AND t.state!='removed' ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MovieGridSlot
	for rows.Next() {
		var s MovieGridSlot
		if err := rows.Scan(&s.TitleID, &s.VersionID, &s.FolderID, &s.State, &s.DownloadID, &s.FileState, &s.Resolution, &s.Runtime); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func MovieGridSizes(ctx context.Context, db database.Lister) (map[int64]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT v.title_id,sum(f.size) FROM titles t JOIN versions v ON v.title_id=t.id JOIN files f ON f.version_id=v.id WHERE t.kind='movie' AND t.state!='removed' AND f.state='present' GROUP BY v.title_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func MovieGridRules(ctx context.Context, db database.Lister) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT v.title_id,coalesce(r.name,'') FROM titles t JOIN versions v ON v.title_id=t.id LEFT JOIN pick_rules r ON r.id=v.pick_rules_id WHERE t.kind='movie' AND t.state!='removed' ORDER BY v.title_id,v.is_main DESC,v.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if _, ok := out[id]; !ok {
			out[id] = name
		}
	}
	return out, rows.Err()
}
