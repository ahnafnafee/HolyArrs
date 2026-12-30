package library

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func execAll(t *testing.T, s *database.Store, qs ...string) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		for _, q := range qs {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// matchMovies: the 1972 movie a folder was matched to, and the 2025 movie of
// the same name it really is. Only the wrong one has an IMDb id.
var matchMovies = &metadata.Static{Movies: []metadata.Movie{
	{Name: "Paper Harbor", Year: 1972, IDs: map[string]string{"tmdb": "1972", "imdb": "tt1972"}, OtherNames: []string{"Harbor of Paper"}, Runtime: 90,
		OriginalLanguage: "it", DigitalDate: d("1999-01-01")},
	{Name: "Paper Harbor", Year: 2025, IDs: map[string]string{"tmdb": "2025"}, Runtime: 120, OriginalLanguage: "en", DigitalDate: d("2025-06-01")},
	{Name: "Paper Harbor Two", Year: 2031, IDs: map[string]string{"tmdb": "2031"}, CinemaDate: d("2031-06-01")},
	{Name: "Heat", Year: 1995, IDs: map[string]string{"tmdb": "949"}, DigitalDate: d("1996-01-01")},
}}

func wrongMovie(t *testing.T) (*Service, *database.Store, int64) {
	t.Helper()
	s := open(t)
	lf := addFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Paper Harbor (1972)", "Paper.Harbor.2025.720p.WEB-DL.mkv"), "video")
	svc := &Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Metadata: matchMovies}
	res, err := svc.Adopt(context.Background(), lf.ID, []AdoptChoice{{Folder: "Paper Harbor (1972)", TMDB: "1972"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	return svc, s, res[0].TitleID
}

func TestChangeMovieMatch(t *testing.T) {
	svc, s, id := wrongMovie(t)
	ctx := context.Background()
	execAll(t, s, `UPDATE titles SET custom_name = 'Mine', name = 'Mine', search_words = '["harbour"]', search_added = '["harbour"]', aliases = '["Harbor of Paper","harbour"]',
		imdb_rating = 5, trakt_rating = 5, artwork = '["poster:old.jpg"]', poster_url = 'https://x/old.jpg', tags = '["anime"]'`)
	before := slotsOf(t, s, id)[0]
	if before.FileID == nil {
		t.Fatalf("no file linked: %+v", before)
	}
	if err := svc.ChangeMatch(ctx, id, "tmdb:2025", domain.System); err != nil {
		t.Fatal(err)
	}
	got := titleBy(t, s, id)
	if got.Name != "Paper Harbor" || got.CustomName != nil || got.Year == nil || *got.Year != 2025 || *got.OriginalLanguage != "en" || got.RuntimeMinutes != 120 {
		t.Fatalf("title %+v", got)
	}
	if len(got.SourceIDs) != 1 || got.SourceIDs["tmdb"] != "2025" || len(got.Aliases) != 0 || len(got.SearchWords) != 0 {
		t.Fatalf("the old movie's ids or names stayed: %v %v %v", got.SourceIDs, got.Aliases, got.SearchWords)
	}
	if got.IMDbRating != nil || got.TraktRating != nil || len(got.Artwork) != 0 || got.PosterURL != "" {
		t.Fatalf("the old movie's scores or poster stayed: %+v", got)
	}
	if len(got.Tags) != 1 || !got.KeepUpToDate {
		t.Fatalf("choices changed: %v %v", got.Tags, got.KeepUpToDate)
	}
	after := slotsOf(t, s, id)[0]
	if after.ID != before.ID || after.FileID == nil || *after.FileID != *before.FileID {
		t.Fatalf("the file did not stay: %+v, was %+v", after, before)
	}
	var n int
	if err := s.Read().QueryRow("SELECT runtime FROM items WHERE title_id = ?", id).Scan(&n); err != nil || n != 120 {
		t.Fatalf("runtime %d %v", n, err)
	}
	var sum string
	if err := s.ReadEvents().QueryRow("SELECT summary FROM events WHERE kind = ? AND title_id = ?", domain.EventMatchChanged, id).Scan(&sum); err != nil ||
		sum != "Changed the match from Mine (1972) to Paper Harbor (2025)" {
		t.Fatalf("event %q %v", sum, err)
	}
	// And back again: the change is its own undo.
	if err := svc.ChangeMatch(ctx, id, "tmdb:1972", domain.System); err != nil || titleBy(t, s, id).SourceIDs["imdb"] != "tt1972" {
		t.Fatalf("back: %v", err)
	}
}

// A movie with no file follows the new movie's dates: one not out yet is not
// looked for, and what was held for the old one is let go.
func TestChangeMovieMatchSlots(t *testing.T) {
	for _, c := range []struct{ state, to string }{{"wanted", "not_out_yet"}, {"held", "not_out_yet"}, {"failed", "not_out_yet"}, {"rejected", "not_out_yet"}, {"needs_a_decision", "not_out_yet"}, {"removed", "removed"}} {
		s := open(t)
		addFolder(t, s)
		svc := &Service{Store: s, Queue: jobs.New(s, jobs.Options{}), Metadata: matchMovies}
		id, err := AddMovie(context.Background(), s, matchMovies.Movies[0], AddOptions{}, nil, now, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		execAll(t, s, "UPDATE slots SET state = '"+c.state+"', next_try_at = '2026-01-01T00:00:00Z'")
		if err := svc.ChangeMatch(context.Background(), id, "tmdb:2031", domain.System); err != nil {
			t.Fatalf("%s: %v", c.state, err)
		}
		if sl := slotsOf(t, s, id)[0]; string(sl.State) != c.to || sl.NextTryAt != nil {
			t.Errorf("%s: slot %s, next try %v", c.state, sl.State, sl.NextTryAt)
		}
	}
}

func TestChangeMatchRefusals(t *testing.T) {
	svc, s, id := wrongMovie(t)
	ctx := context.Background()
	other, err := AddMovie(ctx, s, matchMovies.Movies[3], AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	refused := func(what, to string, want error) {
		t.Helper()
		if err := svc.ChangeMatch(ctx, id, to, domain.System); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
		if got := titleBy(t, s, id); got.SourceIDs["tmdb"] != "1972" || len(got.Aliases) == 0 {
			t.Fatalf("%s changed the title: %+v", what, got)
		}
	}
	refused("same movie", "imdb:tt1972", ErrSameMatch)
	refused("unknown movie", "tmdb:404", metadata.ErrNotFound)
	var dup *AlreadyAddedError
	if err := svc.ChangeMatch(ctx, id, "tmdb:949", domain.System); !errors.As(err, &dup) || dup.TitleID != other {
		t.Errorf("movie already in the Library: %v", err)
	}
	for _, st := range []string{"searching", "chosen", "downloading", "stalled", "importing"} {
		execAll(t, s, "UPDATE slots SET state = '"+st+"'")
		refused(st, "tmdb:2025", ErrTitleBusy)
	}
	execAll(t, s, "UPDATE slots SET state = 'wanted'")
	svc.SlotsDownloading = func(context.Context, *sql.Tx, []int64) (bool, error) { return true, nil }
	refused("running download", "tmdb:2025", ErrTitleBusy)
	svc.SlotsDownloading = nil
	execAll(t, s, `INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, state, subject, params, run_after, dedupe_key, asked_by)
		SELECT 't', '{}', 't', '{}', 'search_slot', 'running', json_object('type', 'slot', 'id', id), '{}', 't', 'x' || id, '{}' FROM slots`)
	refused("running search", "tmdb:2025", ErrTitleBusy)
	execAll(t, s, "UPDATE jobs SET kind = 'feed_check', subject = NULL")
	refused("running feed check", "tmdb:2025", ErrTitleBusy)
	execAll(t, s, "DELETE FROM jobs")
	execAll(t, s, `INSERT INTO never_add (created_at, created_by, updated_at, updated_by, kind, source_ids, name) VALUES ('t','{}','t','{}','movie','{"tmdb":"2025"}','x')`)
	refused("never-add", "tmdb:2025", ErrNeverAdd)
}

// A refresh that read the old movie before the change does not write it back.
func TestRefreshNeverUndoesAMatchChange(t *testing.T) {
	svc, s, id := wrongMovie(t)
	ctx := context.Background()
	svc.Metadata = &refusingMovies{static: matchMovies, ask: func(n int, asked string) error {
		if n == 1 {
			return (&Service{Store: s, Queue: svc.Queue, Metadata: matchMovies}).ChangeMatch(ctx, id, "tmdb:2025", domain.System)
		}
		return nil
	}}
	if _, err := svc.RefreshTitle(ctx, id, domain.System, nil); !errors.Is(err, ErrMatchChanged) {
		t.Fatalf("refresh: %v", err)
	}
	if got := titleBy(t, s, id); got.SourceIDs["tmdb"] != "2025" || *got.Year != 2025 {
		t.Fatalf("the old movie came back: %+v", got)
	}
}

// An artist's albums are swapped for the new artist's, and its files are
// placed on them by the refresh that follows; none moves on disk.
func TestChangeArtistMatch(t *testing.T) {
	svc, s, fm, lf := musicService(t)
	ctx := context.Background()
	labMusicFolder(t, lf.Path)
	const wrong = "90000000-0000-0000-0000-000000000009"
	bad := metadata.Artist{MBID: wrong, Name: "Lab Band", Type: "person", Status: "ended", Albums: []metadata.Album{
		{MBID: "90000000-0000-0000-0000-000000000010", Name: "Old Days", PrimaryType: "album", ReleaseDate: "1971"},
		{MBID: "90000000-0000-0000-0000-000000000011", Name: "Polka", PrimaryType: "album", ReleaseDate: "1972"}}}
	fm.artists[wrong] = bad
	fm.pressings["90000000-0000-0000-0000-000000000010"] = []metadata.Pressing{{MBID: "90000000-0000-0000-0000-000000000012", Name: "Old Days", Status: "official", Date: "1971",
		Formats: []string{"Vinyl"}, Tracks: tracks("bad", "1", "2", "3")}}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Lab Band", ID: "mbid:" + wrong}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("%+v %v", res, err)
	}
	id := res[0].TitleID
	paths := func() (out string) {
		t.Helper()
		if err := s.Read().QueryRow("SELECT group_concat(relative_path, '|') FROM (SELECT relative_path FROM files ORDER BY relative_path)").Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	had := paths()
	if err := svc.ChangeMatch(ctx, id, "mbid:"+labArtist, domain.System); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshArtist(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	// The scan the refresh queues finds the album folder the wrong artist never had.
	if err := svc.handleScan(ctx, &jobs.Run{Job: jobs.Job{Kind: KindScanTitle, Subject: &domain.Subject{Type: "title", ID: id}}}); err != nil {
		t.Fatal(err)
	}
	got := titleBy(t, s, id)
	if got.SourceIDs["musicbrainz"] != labArtist || got.SourceIDs["musicbrainz_was"] != "" || *got.ArtistType != "group" {
		t.Fatalf("artist %+v", got)
	}
	for mbid, al := range albumsOf(t, s, id) {
		if strings.HasPrefix(mbid, "9") {
			t.Errorf("album %s of the old artist stayed", al.Name)
		}
	}
	var linked int
	if err := s.Read().QueryRow(`SELECT count(*) FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ? AND s.file_id IS NOT NULL`, id).Scan(&linked); err != nil || linked != 5 {
		t.Fatalf("tracks with a file %d %v, want 5 (three of Old Days, two of Middle)", linked, err)
	}
	for _, p := range strings.Split(had, "|") {
		if !strings.Contains(paths(), p) {
			t.Fatalf("%s is gone from %s", p, paths())
		}
	}
	if other, err := ArtistByMBID(ctx, s.Read(), wrong); err != nil || other != 0 {
		t.Fatalf("the old artist still counts as in the Library: %d %v", other, err)
	}
	if err := svc.ChangeMatch(ctx, id, "mbid:"+labArtist, domain.System); !errors.Is(err, ErrSameMatch) {
		t.Fatalf("same artist: %v", err)
	}
}

// A refresh still reading the wrong artist's albums never writes them onto
// the new artist's, whose rows can have the same ids.
func TestRefreshNeverFillsAnotherArtistsAlbum(t *testing.T) {
	svc, s, _, lf := musicService(t)
	ctx := context.Background()
	id, _, err := svc.AddArtist(ctx, labArtist, ArtistAddOptions{LibraryFolderID: lf.ID}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	albums, err := database.Select[mediafiles.Part](ctx, s.Read(), "parts", "title_id = ? ORDER BY id", id)
	if err != nil {
		t.Fatal(err)
	}
	old := albums[0]
	execAll(t, s, `UPDATE parts SET source_ids = '{"musicbrainz":"90000000-0000-0000-0000-0000000000aa"}' WHERE id = (SELECT min(id) FROM parts)`)
	ps := labMusic().pressings[rgOld]
	err = s.Write(ctx, func(tx *sql.Tx) error {
		_, err := syncAlbumPressingsTx(ctx, tx, titleBy(t, s, id), old, ps, false, PressingMostTracks, now, domain.System)
		return err
	})
	if !errors.Is(err, ErrMatchChanged) {
		t.Fatalf("written onto another album: %v", err)
	}
	if svc.fillArt(ctx, titleBy(t, s, id), "90000000-0000-0000-0000-0000000000bb", "wrong.jpg", domain.System) {
		t.Fatal("kept another artist's photo")
	}
}
