package requests

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// PersonFolders are the Library folders one person's approved asks land in,
// set in the person editor: 0 is the Request settings' folder, as for
// everyone else. The person never sees them.
type PersonFolders struct {
	Movie int64 `json:"movie"`
	Show  int64 `json:"show"`
	Music int64 `json:"music"`
}

// ReadPersonFolders reads one person's folders (0 for none).
func ReadPersonFolders(ctx context.Context, db database.Querier, userID int64) (PersonFolders, error) {
	var m, s, mu sql.NullInt64
	err := db.QueryRowContext(ctx, personFoldersSQL, userID).Scan(&m, &s, &mu)
	if errors.Is(err, sql.ErrNoRows) {
		return PersonFolders{}, nil
	}
	return PersonFolders{Movie: m.Int64, Show: s.Int64, Music: mu.Int64}, err
}

// SetPersonFolders saves one person's folders; a folder must be there and
// be for that kind. Their limits, qualities and alert targets stay as they are.
func SetPersonFolders(ctx context.Context, st *database.Store, userID int64, f PersonFolders) error {
	for _, x := range []struct {
		id   int64
		kind string
		bad  error
	}{{f.Movie, "movie", library.ErrNotMovieFolder}, {f.Show, "show", library.ErrNotShowFolder}, {f.Music, "music", library.ErrNotMusicFolder}} {
		if x.id == 0 {
			continue
		}
		var lf mediafiles.LibraryFolder
		if err := database.Get(ctx, st.Read(), "library_folders", x.id, &lf); errors.Is(err, database.ErrNotFound) {
			return library.ErrNoFolder
		} else if err != nil {
			return err
		}
		if lf.Kind != x.kind {
			return x.bad
		}
	}
	return st.Write(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(setPersonLimitSQL, userID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return database.ErrNotFound
		}
		_, err := tx.Exec(setPersonFoldersSQL, userID, nilZero(f.Movie), nilZero(f.Show), nilZero(f.Music))
		return err
	})
}

func nilZero(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// personPlace puts the asker's own folder for the ask's kind on set, in
// place of the Request settings' folder, and says true when it did. It
// beats the anime folder (the person's library is theirs); a folder the
// approver picked still wins later. A folder that is gone, or a read that
// fails, is skipped so an approval never waits on it.
func (s *Service) personPlace(ctx context.Context, a domain.Ask, set Settings) (Settings, bool) {
	if a.AskedBy == 0 {
		return set, false
	}
	f, err := ReadPersonFolders(ctx, s.Store.Read(), a.AskedBy)
	if err != nil {
		return set, false
	}
	var id int64
	var to *int64
	kind := a.Kind
	switch a.Kind {
	case "movie":
		id, to = f.Movie, &set.LibraryFolderID
	case "show":
		id, to = f.Show, &set.ShowLibraryFolderID
	case "artist":
		id, to, kind = f.Music, &set.MusicLibraryFolderID, "music"
	}
	if id == 0 {
		return set, false
	}
	var lf mediafiles.LibraryFolder
	if database.Get(ctx, s.Store.Read(), "library_folders", id, &lf) != nil || lf.Kind != kind {
		return set, false
	}
	*to = id
	return set, true
}
