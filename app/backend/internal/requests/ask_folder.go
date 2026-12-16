package requests

import (
	"context"
	"errors"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// ErrAskFolder refuses a Library folder chosen when asking that is not a
// folder of the title's kind that titles can be added to.
var ErrAskFolder = errors.New("library_folder_id is not a Library folder for this kind; GET /api/v1/library-folders lists them")

type askFolderKey struct{}

// WithAskFolder marks ctx with the Library folder a request chose;
// a request made under it keeps the folder, and approving it uses it
// unless the approver picks another. 0 leaves ctx as it is.
func WithAskFolder(ctx context.Context, id int64) context.Context {
	if id == 0 {
		return ctx
	}
	return context.WithValue(ctx, askFolderKey{}, id)
}

func askFolder(ctx context.Context) int64 {
	id, _ := ctx.Value(askFolderKey{}).(int64)
	return id
}

// withFolder puts the chosen folder on a when it has none yet.
func withFolder(ctx context.Context, a *domain.Ask) *domain.Ask {
	if f := askFolder(ctx); f != 0 && a.LibraryFolderID == nil {
		a.LibraryFolderID = &f
	}
	return a
}

// folderKind is the Library folder kind an ask of kind lands in.
func folderKind(kind string) string {
	switch kind {
	case "artist":
		return "music"
	case "":
		return "movie"
	}
	return kind
}

// CheckAskFolder says whether id is a folder an ask of kind may choose:
// one of that kind that titles can be added to (not a look-only one).
func CheckAskFolder(ctx context.Context, db database.Querier, kind string, id int64) error {
	if !library.UsableDefault(ctx, db, "library_folders", folderKind(kind), id) {
		return ErrAskFolder
	}
	return nil
}

// askedFolder is the folder an approval uses when the approver picked
// none: the one chosen when asking, while it is still usable for the kind.
func askedFolder(ctx context.Context, db database.Querier, a domain.Ask, picked int64) int64 {
	if picked != 0 || a.LibraryFolderID == nil {
		return picked
	}
	if CheckAskFolder(ctx, db, a.Kind, *a.LibraryFolderID) != nil {
		return 0 // removed or changed since: the usual folder
	}
	return *a.LibraryFolderID
}
