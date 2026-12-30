package library

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Disc images. A movie kept as one .iso in its own folder of a look-only
// Library folder is that movie's copy, as Radarr counts it.
// HolyArrs never mounts or unpacks it. Downloads, imports and writable
// folders keep to videos.

// lookOnlyImages lists the disc images directly in a movie folder of a
// look-only Library folder, samples and extras aside. vids are the folder's
// videos: any of them that is not an extra is the movie, so there are none.
func lookOnlyImages(lf mediafiles.LibraryFolder, folder string, vids []AdoptVideo) []AdoptVideo {
	if !lf.LookOnly || lf.Kind != "movie" || folder == "" || slices.ContainsFunc(vids, func(v AdoptVideo) bool {
		return !movieExtraIn(folder, strings.TrimPrefix(v.Path, folder+"/"))
	}) {
		return nil
	}
	dir := filepath.Join(lf.Path, filepath.FromSlash(folder))
	ents, _ := os.ReadDir(dir) // a folder that can't be read has none
	var out []AdoptVideo
	for _, e := range ents {
		name := e.Name()
		if !importer.IsDiscImage(name) || importer.IsAppleDouble(name) || sampleVideo(name) || movieExtraIn(folder, name) {
			continue
		}
		fi, err := e.Info()
		if linked, ok := importer.LinkedFile(filepath.Join(dir, name)); ok {
			fi, err = linked, nil
		}
		if err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			out = append(out, AdoptVideo{Path: path.Join(folder, name), Size: fi.Size()})
		}
	}
	return out
}

// withLookOnlyImages is vids, the videos of v's movie folder, and its disc
// images. Several of them are listed like several videos: none is linked.
func withLookOnlyImages(lf mediafiles.LibraryFolder, v mediafiles.Version, vids []AdoptVideo) []AdoptVideo {
	if v.SharedFolder {
		return vids
	}
	return append(vids, lookOnlyImages(lf, v.FolderName, vids)...)
}

// newImageBeside says the movie folder of rel, an image that is gone, holds a
// disc image the database does not know.
func newImageBeside(lf mediafiles.LibraryFolder, rel string, known map[string]bool) bool {
	return slices.ContainsFunc(lookOnlyImages(lf, path.Dir(rel), nil), func(v AdoptVideo) bool { return !known[strings.ToLower(v.Path)] })
}

// HoldsLookOnlyImage says folder, a movie folder of Library folder lfID,
// holds one disc image a rescan links as the movie.
func (s *Service) HoldsLookOnlyImage(ctx context.Context, lfID int64, folder string) bool {
	var lf mediafiles.LibraryFolder
	return database.Get(ctx, s.Store.Read(), "library_folders", lfID, &lf) == nil && len(lookOnlyImages(lf, folder, nil)) == 1
}

// videoOverImage drops the disc images from the found files of a movie
// folder when there is a video among them: an image noted earlier and never
// linked must not keep a later video from being the copy.
func videoOverImage(notes []mediafiles.File) []mediafiles.File {
	image := func(f mediafiles.File) bool { return importer.IsDiscImage(f.RelativePath) }
	if !slices.ContainsFunc(notes, func(f mediafiles.File) bool { return !image(f) }) {
		return notes
	}
	return slices.DeleteFunc(slices.Clone(notes), image)
}
