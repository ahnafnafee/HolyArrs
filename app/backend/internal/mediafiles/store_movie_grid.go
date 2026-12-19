package mediafiles

import (
	"context"
	"encoding/json"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// MovieGridKey holds the local fields the default Movies order and visibility check read.
type MovieGridKey struct {
	ID        int64      `db:"id"`
	Year      *int       `db:"year"`
	Name      string     `db:"name"`
	Rating    string     `db:"rating"`
	Keep      bool       `db:"keep_up_to_date"`
	Cinema    *time.Time `db:"cinema_date"`
	Digital   *time.Time `db:"digital_date"`
	Physical  *time.Time `db:"physical_date"`
	Runtime   int        `db:"runtime_minutes"`
	Score     *float64   `db:"score"`
	Votes     int        `db:"votes"`
	CreatedAt time.Time  `db:"created_at"`
}

func MovieGridKeys(ctx context.Context, s *database.Store) ([]MovieGridKey, error) {
	return database.Select[MovieGridKey](ctx, s.Reader(ctx), "titles", "kind='movie' AND state!='removed'")
}

// MoviesByOrderedIDs keeps the page order while loading complete records for enrichment.
func MoviesByOrderedIDs(ctx context.Context, s *database.Store, ids []int64) ([]Title, error) {
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// The page already names at most 100 primary keys. Using titles_kind here
	// makes SQLite walk every movie again to test whether its ID is in the page.
	titles, err := database.Select[Title](ctx, s.Reader(ctx), "titles NOT INDEXED", "kind='movie' AND state!='removed' AND id IN (SELECT value FROM json_each(?))", string(data))
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Title, len(titles))
	for i := range titles {
		byID[titles[i].ID] = &titles[i]
	}
	ordered := make([]Title, 0, len(titles))
	for _, id := range ids {
		if t := byID[id]; t != nil {
			ordered = append(ordered, *t)
		}
	}
	return ordered, nil
}

func MovieGridSearchIDs(ctx context.Context, s *database.Store, query string) (map[int64]bool, error) {
	rows, err := searchTitleRecords[struct {
		ID int64 `db:"id"`
	}](ctx, s, query, "movie")
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]bool, len(rows))
	for _, row := range rows {
		ids[row.ID] = true
	}
	return ids, nil
}
