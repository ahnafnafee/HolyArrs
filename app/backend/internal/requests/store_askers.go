package requests

import (
	"context"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AskersByTitle lists, per Library title, the people who asked for it
// (asks turned down left out).
func AskersByTitle(ctx context.Context, db database.Lister) (map[int64][]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT a.title_id, p.user_id FROM asks a JOIN ask_people p ON p.ask_id = a.id
		WHERE a.title_id IS NOT NULL AND a.state != 'turned_down' ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var title, user int64
		if err := rows.Scan(&title, &user); err != nil {
			return nil, err
		}
		out[title] = append(out[title], user)
	}
	return out, rows.Err()
}

// OpenAskTitles lists the Library titles with an ask that is not available
// yet: clean-up rules leave those alone.
func OpenAskTitles(ctx context.Context, db database.Lister) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT DISTINCT title_id FROM asks WHERE title_id IS NOT NULL AND state IN ('asked', 'approved')")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// LibraryMovieViews includes participants only on asks the caller can open.
func (s *Service) LibraryMovieViews(ctx context.Context, all bool, viewerID int64) ([]View, error) {
	const movies = "a.title_id IS NOT NULL AND a.kind='movie'"
	if all {
		return s.Views(ctx, movies)
	}
	return s.Views(ctx, movies+" AND EXISTS (SELECT 1 FROM ask_people p WHERE p.ask_id=a.id AND p.user_id=?)", viewerID)
}
