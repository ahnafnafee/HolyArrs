package movies

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A series kept complete skips a movie already on a media server and adds
// one not owned as before (#1067).
func TestCompleteSeriesSkipsOwned(t *testing.T) {
	s := open(t)
	lf := addFolder(t, s)
	ctx := context.Background()
	have, owned, wanted := seriesMovie("1", "Dune", 2021), seriesMovie("3", "Dune: Messiah", 2024), seriesMovie("6", "Dune: Sands", 2025)
	src := &seriesSource{Static: &metadata.Static{Movies: []metadata.Movie{have, owned, wanted}}, parts: []metadata.DiscoverItem{
		{TMDBID: "1", Kind: "movie", Name: "Dune", Released: "2021-10-22"},
		{TMDBID: "3", Kind: "movie", Name: "Dune: Messiah", Released: "2024-03-01"},
		{TMDBID: "6", Kind: "movie", Name: "Dune: Sands", Released: "2025-03-01"},
	}}
	svc := &library.Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Metadata: src, Now: func() time.Time { return now },
		OwnedOn: func(ctx context.Context, kind string, ids map[string]string) ([]string, error) {
			return mediaservers.OwnedOn(ctx, s.Read(), kind, ids)
		}}
	if _, err := library.AddMovie(ctx, s, have, library.AddOptions{LibraryFolderID: lf.ID}, nil, now, domain.System); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url) VALUES ('a', '{}', 'a', '{}', 'Debrid Plex', 'plex', 'http://plex.lan:32400')`)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		_, err = tx.Exec(`INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (?, 'movie', 'tmdb:3', '1', 'a')`, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cs, err := ListCollections(ctx, s.Read())
	if err != nil || len(cs) != 1 {
		t.Fatalf("collections %+v %v", cs, err)
	}
	if err := SetKeepComplete(ctx, svc, cs[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.CompleteSeries(ctx, domain.System); err != nil || n != 1 {
		t.Fatalf("added %d, err %v", n, err)
	}
	var messiah, sands int
	_ = s.Read().QueryRow("SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') = '3'").Scan(&messiah)
	_ = s.Read().QueryRow("SELECT count(*) FROM titles WHERE json_extract(source_ids, '$.tmdb') = '6'").Scan(&sands)
	if messiah != 0 || sands != 1 {
		t.Fatalf("owned added %d, not owned added %d", messiah, sands)
	}
}
