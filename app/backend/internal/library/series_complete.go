package library

import (
	"context"
	"log"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// maxSeriesAdds caps the movies one run adds to series kept complete, so a
// newly kept long series fills over a few days instead of all at once.
const maxSeriesAdds = 50

// keptSeries is one movie series marked Keep this series complete, with the
// Library folder and Pick rules of its newest movie in the Library.
type keptSeries struct {
	ID      int64
	TMDB    string
	Name    string
	Folder  int64
	Rules   int64
	HasMain bool
}

// CompleteSeries adds the released movies of every series kept complete
// that the Library has never had (#1203). A movie someone removed, one on
// the Never-add list, or one not out yet is left alone. The new movies go
// where the series' newest movie is, kept up to date, searched at once.
func (s *Service) CompleteSeries(ctx context.Context, by domain.Actor) (int, error) {
	lister, ok := metadata.ExploreListerFor(ctx, s.Metadata)
	if !ok {
		return 0, nil
	}
	cl, ok := lister.(metadata.CollectionLister)
	if !ok {
		return 0, nil
	}
	series, err := s.keptSeries(ctx)
	if err != nil || len(series) == 0 {
		return 0, err
	}
	today := s.now().Format("2006-01-02")
	added := 0
	for _, c := range series {
		if !c.HasMain {
			continue
		}
		parts, err := cl.CollectionParts(ctx, c.TMDB)
		if err != nil {
			if ctx.Err() != nil {
				return added, ctx.Err()
			}
			log.Printf("library: keep series complete: %s: %v", c.Name, err)
			continue
		}
		for _, p := range parts {
			if added >= maxSeriesAdds {
				return added, nil
			}
			if p.Kind != "movie" || p.TMDBID == "" || p.Released == "" || p.Released > today {
				continue
			}
			skip, err := s.seriesSkip(ctx, p.TMDBID)
			if err != nil {
				return added, err
			}
			if skip {
				continue
			}
			if s.OwnedOn != nil {
				on, err := s.OwnedOn(ctx, "movie", map[string]string{"tmdb": p.TMDBID})
				if err != nil {
					return added, err
				}
				if len(on) > 0 {
					log.Printf("library: keep series complete: %s: %s: skipped, already on %s", c.Name, p.Name, on[0])
					continue
				}
			}
			m, err := s.Metadata.Movie(ctx, "tmdb:"+p.TMDBID)
			if err != nil {
				if ctx.Err() != nil {
					return added, ctx.Err()
				}
				log.Printf("library: keep series complete: %s: %s: %v", c.Name, p.Name, err)
				continue
			}
			keep := true
			opt := AddOptions{LibraryFolderID: c.Folder, PickRulesID: c.Rules, KeepUpToDate: &keep, SearchOnAdd: true, WhyAdded: "series_follow"}
			if _, _, err := s.Add(ctx, m, opt, by); err != nil {
				log.Printf("library: keep series complete: %s: %s: %v", c.Name, p.Name, err)
				continue
			}
			added++
		}
	}
	return added, nil
}

func (s *Service) keptSeries(ctx context.Context) ([]keptSeries, error) {
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT c.id, substr(c.source_id, 6), c.name,
			COALESCE((SELECT v.library_folder_id FROM versions v JOIN movie_collection_titles ct ON ct.title_id = v.title_id
				JOIN titles t ON t.id = v.title_id WHERE ct.collection_id = c.id AND v.is_main = 1 AND t.state != 'removed'
				ORDER BY t.id DESC LIMIT 1), 0),
			COALESCE((SELECT v.pick_rules_id FROM versions v JOIN movie_collection_titles ct ON ct.title_id = v.title_id
				JOIN titles t ON t.id = v.title_id WHERE ct.collection_id = c.id AND v.is_main = 1 AND t.state != 'removed'
				ORDER BY t.id DESC LIMIT 1), 0)
		FROM movie_collections c WHERE c.keep_complete = 1 AND substr(c.source_id, 1, 5) = 'tmdb:' ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []keptSeries
	for rows.Next() {
		var c keptSeries
		if err := rows.Scan(&c.ID, &c.TMDB, &c.Name, &c.Folder, &c.Rules); err != nil {
			return nil, err
		}
		c.TMDB = strings.TrimSpace(c.TMDB)
		c.HasMain = c.Folder > 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// seriesSkip: the movie is or was in the Library (removed ones stay
// removed), or is on the Never-add list.
func (s *Service) seriesSkip(ctx context.Context, tmdb string) (bool, error) {
	var n int
	err := s.Store.Read().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM titles WHERE kind = 'movie' AND json_extract(source_ids, '$.tmdb') = ?) +
		(SELECT count(*) FROM never_add WHERE kind = 'movie' AND json_extract(source_ids, '$.tmdb') = ?)`, tmdb, tmdb).Scan(&n)
	return n > 0, err
}

// MoviesNotAdded lists the TMDB ids CompleteSeries never adds, as seriesSkip
// answers for one.
func MoviesNotAdded(ctx context.Context, db Reader) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM (SELECT json_extract(source_ids, '$.tmdb') AS id FROM titles WHERE kind = 'movie'
		UNION SELECT json_extract(source_ids, '$.tmdb') FROM never_add WHERE kind = 'movie') WHERE id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// completeSeriesAfterRefresh runs CompleteSeries at the end of the daily
// movie refresh; a failure is logged and never fails the refresh.
func (s *Service) completeSeriesAfterRefresh(ctx context.Context, by domain.Actor, timeout time.Duration) int {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	n, err := s.CompleteSeries(ctx, by)
	if err != nil && ctx.Err() == nil {
		log.Printf("library: keep series complete: %v", err)
	}
	return n
}
