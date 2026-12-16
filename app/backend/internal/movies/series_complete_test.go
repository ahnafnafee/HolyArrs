package movies

import (
	"context"
	"database/sql"
	"net/url"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// seriesSource is a details source that also lists one TMDB collection.
type seriesSource struct {
	*metadata.Static
	parts []metadata.DiscoverItem
	asked int
}

func (s *seriesSource) ExploreList(context.Context, string, string, url.Values) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (s *seriesSource) PersonCredits(context.Context, string) ([]metadata.DiscoverItem, error) {
	return nil, nil
}
func (s *seriesSource) GenreID(context.Context, string, string) (int64, error) { return 0, nil }
func (s *seriesSource) CollectionParts(context.Context, string) ([]metadata.DiscoverItem, error) {
	s.asked++
	return s.parts, nil
}

func seriesMovie(tmdb, name string, year int) metadata.Movie {
	return metadata.Movie{Name: name, Year: year, IDs: map[string]string{"tmdb": tmdb}, Runtime: 120, OriginalLanguage: "en",
		CollectionKnown: true, Collection: &metadata.MovieCollection{ID: "726871", Name: "Dune Collection"}}
}

// TestCompleteSeriesAddsOnlyReleasedNeverOwnedMovies: a series kept
// complete gets its released movies the Library never had; a removed one,
// a Never-add one and one not out yet are left alone, and a second run adds
// nothing again (#1203).
func TestCompleteSeriesAddsOnlyReleasedNeverOwnedMovies(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	owned, removed, wanted, never, soon := seriesMovie("1", "Dune", 2021), seriesMovie("2", "Dune: Removed", 2022), seriesMovie("3", "Dune: Messiah", 2024), seriesMovie("4", "Dune: Never", 2025), seriesMovie("5", "Dune: Soon", 2027)
	src := &seriesSource{Static: &metadata.Static{Movies: []metadata.Movie{owned, removed, wanted, never, soon}}, parts: []metadata.DiscoverItem{
		{TMDBID: "1", Kind: "movie", Name: "Dune", Released: "2021-10-22"},
		{TMDBID: "2", Kind: "movie", Name: "Dune: Removed", Released: "2022-01-01"},
		{TMDBID: "3", Kind: "movie", Name: "Dune: Messiah", Released: "2024-03-01"},
		{TMDBID: "4", Kind: "movie", Name: "Dune: Never", Released: "2025-01-01"},
		{TMDBID: "5", Kind: "movie", Name: "Dune: Soon", Released: "2027-12-18"},
	}}
	svc := &library.Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Metadata: src, Now: func() time.Time { return now }}
	if _, err := library.AddMovie(ctx, s, owned, library.AddOptions{LibraryFolderID: lf.ID}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	gone, err := library.AddMovie(ctx, s, removed, library.AddOptions{LibraryFolderID: lf.ID}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE titles SET state = 'removed' WHERE id = ?", gone); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO never_add(kind, name, source_ids, created_at, created_by, updated_at, updated_by) VALUES('movie', 'Dune: Never', '{"tmdb":"4"}', ?1, '{"kind":"system"}', ?1, '{"kind":"system"}')`, now.Format(time.RFC3339))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Off: nothing is added and nothing is looked up.
	if n, err := svc.CompleteSeries(ctx, domain.System); err != nil || n != 0 || src.asked != 0 {
		t.Fatalf("off: added %d, asked %d, err %v", n, src.asked, err)
	}
	cs, err := ListCollections(ctx, s.Read())
	if err != nil || len(cs) != 1 || cs[0].KeepComplete {
		t.Fatalf("collections %+v %v", cs, err)
	}
	if err := SetKeepComplete(ctx, svc, cs[0].ID, true); err != nil {
		t.Fatal(err)
	}
	n, err := svc.CompleteSeries(ctx, domain.System)
	if err != nil || n != 1 {
		t.Fatalf("on: added %d, err %v", n, err)
	}
	var name string
	var folder int64
	if err := s.Read().QueryRow(`SELECT t.name, v.library_folder_id FROM titles t JOIN versions v ON v.title_id = t.id AND v.is_main = 1
		WHERE json_extract(t.source_ids, '$.tmdb') = '3'`).Scan(&name, &folder); err != nil || name != "Dune: Messiah" || folder != lf.ID {
		t.Fatalf("added %q in folder %d (want %d), err %v", name, folder, lf.ID, err)
	}
	var others int
	if err := s.Read().QueryRow(`SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') IN ('4', '5')`).Scan(&others); err != nil || others != 0 {
		t.Fatalf("never-add or unreleased added: %d, err %v", others, err)
	}
	if n, err := svc.CompleteSeries(ctx, domain.System); err != nil || n != 0 {
		t.Fatalf("second run added %d, err %v", n, err)
	}
	if err := SetKeepComplete(ctx, svc, 9999, true); err != ErrCollectionNotFound {
		t.Fatalf("unknown series: %v", err)
	}
}
