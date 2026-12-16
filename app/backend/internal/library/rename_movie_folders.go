package library

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// movieFolderMove works out a movie's new folder when the movie folder
// pattern or group folder changes, or why its folder stays put. restyle is
// true when the move comes only from words already on the Title (not from
// file facts such as quality): an import never makes that change by itself.
// A folder shared with other movies keeps its name.
func movieFolderMove(ns mediafiles.NamingSettings, t mediafiles.Title, v mediafiles.Version, root, from, to string, facts mediafiles.NameFacts, rows *planRows) (string, string, bool) {
	dir := v.FolderName
	if dir == "" {
		return to, "", false
	}
	parent, base := path.Dir(dir), path.Base(dir)
	facts.Genre = firstGenre(t.Genres)
	restyle := false
	if nb := mediafiles.Folder(ns, facts); nb != mediafiles.Folder(ns, mediafiles.NameFacts{Title: facts.Title, Year: facts.Year, TMDB: facts.TMDB, TVDB: facts.TVDB, IMDB: facts.IMDB, Genre: facts.Genre}) {
		base = nb // the pattern holds words from the file
	} else if !v.SharedFolder {
		// A second copy keeps the [label] that tells its folder apart.
		if l := " [" + v.Label + "]"; !v.IsMain && strings.HasSuffix(base, l) {
			nb += l
		}
		restyle, base = nb != base, nb
	}
	if parent == "." {
		if g := mediafiles.MovieGroupFolderFor(ns, facts); g != "" {
			parent = g
		}
	}
	nd := path.Join(parent, base)
	if nd == dir {
		return to, "", false
	}
	keep := "the folder keeps its name " + path.Base(dir) + ": "
	if path.Dir(from) != dir || path.Dir(to) != dir {
		return to, keep + "the file is not straight inside its movie folder", restyle
	}
	if other, err := os.Stat(filepath.Join(root, filepath.FromSlash(nd))); err == nil {
		if self, _ := os.Stat(filepath.Join(root, filepath.FromSlash(dir))); !os.SameFile(self, other) {
			return to, keep + "a folder named " + path.Base(nd) + " is already there", restyle
		} else if strings.EqualFold(nd, dir) {
			// Only the case differs on a disk that ignores case: moving
			// the file would not change the folder's name.
			return to, "", false
		}
	}
	dirAbs := filepath.Join(root, filepath.FromSlash(dir))
	d := rows.index(dirAbs)
	if d == nil {
		return to, keep + "the folder cannot be read", restyle
	}
	stem := strings.TrimSuffix(path.Base(from), path.Ext(from))
	for _, e := range d.ents {
		n := e.Name()
		if n == path.Base(from) || e.Type().IsRegular() && (subtitleNames().IsBeside(stem, n) || isOwnIDFile(filepath.Join(dirAbs, n))) {
			continue
		}
		if ok, why := movesWithMovie(dirAbs, e); !ok {
			return to, keep + why, restyle
		}
	}
	return path.Join(nd, path.Base(to)), "", restyle
}

// extraVideoDirs are the extras folders media servers (Plex, Jellyfin,
// Emby, Kodi) know beside a movie: videos inside them are extras.
var extraVideoDirs = map[string]bool{
	"extras": true, "featurettes": true, "behind the scenes": true, "deleted scenes": true, "interviews": true,
	"scenes": true, "shorts": true, "trailers": true, "other": true, "clips": true, "sample": true, "samples": true,
	"backdrops": true, "theme-music": true, "extrafanart": true, "extrathumbs": true, ".actors": true,
}

// extraVideoEnds are the name endings media servers read as an extra video
// beside a movie (Jellyfin and Emby's -trailer, -sample...).
var extraVideoEnds = []string{"-trailer", ".trailer", "-sample", ".sample", "-scene", "-clip", "-interview",
	"-behindthescenes", "-deleted", "-deletedscene", "-featurette", "-short", "-other", "-extra"}

// isExtraVideo says a video file's name marks it as an extra of the movie.
func isExtraVideo(name string) bool {
	stem := strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
	if stem == "sample" || stem == "trailer" {
		return true
	}
	for _, e := range extraVideoEnds {
		if strings.HasSuffix(stem, e) {
			return true
		}
	}
	return false
}

// movesWithMovie says whether an entry of a movie folder moves with the
// folder, the way Radarr moves the whole folder: every file and folder does,
// except another video (a second movie or version that is not named as an
// extra), a folder holding one outside the known extras folders, and links
// (they may point anywhere). dir is the folder's path. It returns the reason
// when the entry keeps the folder where it is.
func movesWithMovie(dir string, e os.DirEntry) (bool, string) {
	n := e.Name()
	switch {
	case e.Type()&os.ModeSymlink != 0 || !e.IsDir() && !e.Type().IsRegular():
		return false, "it also holds " + n + ", a link"
	case e.IsDir():
		if extraVideoDirs[strings.ToLower(n)] {
			return true, ""
		}
		if v := firstVideo(filepath.Join(dir, n)); v != "" {
			return false, "it also holds " + path.Join(n, v) + ", another video"
		}
		return true, ""
	case importer.IsVideo(path.Ext(n)) && !isExtraVideo(n):
		return false, "it also holds " + n + ", another video"
	}
	return true, ""
}

// firstVideo returns the first video (or link) found under d, relative to
// it, or "" when there is none. It stops after a few thousand entries and
// then answers as if one was found, so a huge folder stays put.
func firstVideo(d string) string {
	found, seen := "", 0
	_ = filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
		if seen++; err != nil || seen > 5000 {
			found = "a folder too large to check"
			return filepath.SkipAll
		}
		if p != d && (e.Type()&os.ModeSymlink != 0 || !e.IsDir() && importer.IsVideo(path.Ext(e.Name()))) {
			found, _ = filepath.Rel(d, p)
			found = filepath.ToSlash(found)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
