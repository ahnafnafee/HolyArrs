package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// RepointMissingFolders makes a movie's or show's stored folder follow
// the saved naming settings when that folder is not on disk and holds no
// File yet: the name is built again from the settings, and a folder
// already there under that or a close name is used. Folders that exist
// keep their names, so nothing is moved. Run it in the transaction that
// saves the naming settings.
func RepointMissingFolders(ctx context.Context, tx *sql.Tx, ns mediafiles.NamingSettings) error {
	vs, err := mediafiles.FolderlessVersions(ctx, tx)
	if err != nil {
		return err
	}
	takenBy := map[int64]map[string]bool{}
	for _, v := range vs {
		var lf mediafiles.LibraryFolder
		var t mediafiles.Title
		if err := mediafiles.LoadLibraryFolder(ctx, tx, v.LibraryFolderID, &lf); err != nil {
			return err
		}
		if st, err := os.Stat(lf.Path); err != nil || !st.IsDir() {
			continue // a folder that is not there (a dropped mount) says nothing
		}
		if _, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(v.FolderName))); err == nil {
			continue
		}
		if err := mediafiles.LoadTitle(ctx, tx, v.TitleID, &t); err != nil {
			return err
		}
		year := 0
		if t.Year != nil {
			year = *t.Year
		}
		facts := mediafiles.NameFacts{Title: t.Name, Year: year, TMDB: t.SourceIDs["tmdb"], TVDB: t.SourceIDs["tvdb"], IMDB: t.SourceIDs["imdb"], Genre: firstGenre(t.Genres)}
		want := mediafiles.MovieFolder(ns, facts)
		if lf.Kind == "show" {
			want = mediafiles.ShowFolderIn(ns, facts)
		}
		fold := FoldsCase(lf.Path)
		taken, ok := takenBy[lf.ID]
		if !ok {
			// Read once per Library folder: a save with thousands of
			// wanted titles stays one pass, not one query a title.
			taken = map[string]bool{}
			names, err := mediafiles.VersionFolderNames(ctx, tx, lf.ID)
			if err != nil {
				return err
			}
			for _, n := range names {
				taken[FolderKey(n, fold)] = true
			}
			takenBy[lf.ID] = taken
		}
		delete(taken, FolderKey(v.FolderName, fold))
		to := FindFolder(lf.Path, want, TitleFacts(&t, year), func(d string) bool { return taken[FolderKey(d, fold)] })
		if to == "" || to == v.FolderName || taken[FolderKey(to, fold)] {
			taken[FolderKey(v.FolderName, fold)] = true
			continue
		}
		if err := mediafiles.SetVersionFolderName(ctx, tx, v.ID, to); err != nil {
			return err
		}
		taken[FolderKey(to, fold)] = true
	}
	return nil
}
