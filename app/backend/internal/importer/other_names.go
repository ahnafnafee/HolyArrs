package importer

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// OtherNames are the names a Title's files may carry besides its own: its
// alternative titles, its original title and, under the user's own title,
// the metadata source's name.
func OtherNames(ti mediafiles.Title) []string {
	out := append([]string{}, ti.Aliases...)
	if n := ti.SearchName(); n != ti.Name {
		out = append(out, n)
	}
	if ti.OriginalName != nil && *ti.OriginalName != "" && *ti.OriginalName != ti.Name {
		out = append(out, *ti.OriginalName)
	}
	return out
}

// otherTitles are the library's Titles of a kind other than the one being
// imported, which a grabbed file must not name.
func otherTitles(ctx context.Context, db *sql.DB, kind string, id int64) ([]mediafiles.TitleRef, error) {
	titles, err := database.Select[mediafiles.Title](ctx, db, "titles", "kind = ? AND id != ? AND state != 'removed'", kind, id)
	if err != nil {
		return nil, err
	}
	refs := make([]mediafiles.TitleRef, 0, len(titles))
	for _, t := range titles {
		year := 0
		if t.Year != nil {
			year = *t.Year
		}
		refs = append(refs, mediafiles.TitleRef{ID: t.ID, Name: t.Name, Aliases: OtherNames(t), Year: year, Kind: t.Kind})
	}
	return refs, nil
}

// titleNames are a title's own name and its other names.
func titleNames(ti mediafiles.Title) []string { return append([]string{ti.Name}, OtherNames(ti)...) }
