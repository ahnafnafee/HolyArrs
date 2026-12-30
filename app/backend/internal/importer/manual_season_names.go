package importer

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// matchByHand finds the Title of a file read as p: by the show folder it sits
// in when its name is an episode's numbers alone, else by the file's name, its
// folder's, or a season's name in the file's name. named is the season such a
// name gave, 0 for the others. stops are the folders that name no show.
func matchByHand(f *ByHandFile, p releasename.Result, refs []mediafiles.TitleRef, stops []string) (m mediafiles.Match, named int) {
	own := releasename.Parse(filepath.Base(f.Path), releasename.Hints{Size: f.Size})
	if own.Title.Value == "" && own.Show != nil && len(own.Show.Episodes) > 0 && !rePartFile.MatchString(filepath.Base(f.Path)) {
		// A folder with no season reads as a movie, and an episode is never one.
		if m = byShowFolder(f, own, refs, stops); m.Title != nil || !p.IsShow() {
			return m, 0
		}
	}
	if m = mediafiles.MatchTitle(p, refs); m.Title != nil {
		return m, 0
	}
	if fp := releasename.Parse(filepath.Base(filepath.Dir(f.Path)), releasename.Hints{Size: f.Size}); fp.Title.Value != "" {
		if fm := mediafiles.MatchTitle(fp, refs); fm.Title != nil {
			return fm, 0
		}
	}
	if sm, season := bySeasonName(f, refs); sm.Title != nil {
		return sm, season
	}
	return m, 0
}

var (
	// reFolderYears is a year range with no parentheses around it, which would
	// otherwise stay in the show's name ("Show.2005-2017.HDRip").
	reFolderYears = regexp.MustCompile(`([\s._]((?:19|20)\d\d))\s?[-–]\s?(?:19|20)\d\d\b`)
	// reLastYear is a year that ends a folder's name ("Show 2005"), which the
	// parser leaves in the name.
	reLastYear = regexp.MustCompile(`^(.+) ((?:19|20)\d\d)$`)
	// rePartFolder is a folder inside a show's that is no show itself. Folders
	// like "Season 1" give no name at all, so they need no rule.
	rePartFolder = regexp.MustCompile(`(?i)^(?:specials|(?:cd|dis[ck]|dvd)[ ._-]?\d{1,2})$`)
	// rePartFile is a file named "Part 2" alone. The parser takes season 1 for
	// it, which is a guess, and it may as well be half of a movie.
	rePartFile = regexp.MustCompile(`(?i)^(?:\[[^\]]*\])?[\W_]*(?:part|pt)`)
)

// byShowFolder matches own, a file named by its numbers alone
// ("s01e04_Flood.avi"), to the show its folders name, past season folders
// ("Season_01"). The nearest folder that gives a name decides, so a folder of
// another show is never skipped.
func byShowFolder(f *ByHandFile, own releasename.Result, refs []mediafiles.TitleRef, stops []string) mediafiles.Match {
	stop := func(dir string) bool {
		return slices.ContainsFunc(stops, func(s string) bool { return samePath(s, dir) })
	}
	for dir := filepath.Dir(f.Path); dir != filepath.Dir(dir) && !stop(dir); dir = filepath.Dir(dir) {
		if rePartFolder.MatchString(filepath.Base(dir)) {
			continue
		}
		name := reFolderYears.ReplaceAllString(filepath.Base(dir), "$1")
		fp := releasename.Parse(name, releasename.Hints{Size: f.Size, Show: true})
		if fp.Title.Value == "" {
			continue
		}
		if g := reLastYear.FindStringSubmatch(fp.Title.Value); g != nil && fp.Year.Value == 0 {
			fp.Title.Value = g[1]
			fp.Year.Value, _ = strconv.Atoi(g[2])
		}
		// The file is the episode, the folder only names its show. A year in it
		// must be the show's, as watched folders import this with nobody looking.
		own.Title, own.Year, own.Group = fp.Title, fp.Year, fp.Group
		return mediafiles.MatchRelease(own, refs)
	}
	return mediafiles.Match{}
}

// showFolderStops are the folders that never name a show: the import places,
// and the folder that holds a finished download.
func showFolderStops(ps ByHandPlaces) []string {
	var out []string
	for _, p := range ps.all() {
		out = append(out, filepath.Clean(p))
		if real, err := filepath.EvalSymlinks(p); err == nil {
			out = append(out, real)
		}
	}
	for _, p := range ps.Downloads {
		out = append(out, filepath.Dir(filepath.Clean(p)))
	}
	return out
}

// bySeasonName matches a file that names its show with a season's name
// ("Show Rising - 03") to the show. Only a name that needs the season's name
// to match counts, and one with a year or with no clear episode number ("Show
// Rising 3 1080p") may well be a movie, so it matches nothing.
func bySeasonName(f *ByHandFile, refs []mediafiles.TitleRef) (mediafiles.Match, int) {
	name, h := filepath.Base(f.Path), releasename.Hints{Size: f.Size, Show: true}
	plain, p := releasename.Parse(name, h), mediafiles.ParseForLibrary(name, h, refs)
	if !p.IsShow() || mediafiles.IsPack(p) || p.Year.Value > 0 || plain.Year.Value > 0 || !plain.IsShow() && p.Fix == 0 ||
		mediafiles.MatchTitle(plain, refs).Title != nil || p.Show == nil || len(p.Show.Seasons) != 1 {
		return mediafiles.Match{}, 0
	}
	return mediafiles.MatchTitle(p, refs), p.Show.Seasons[0]
}

// EpisodeFileNames is the names of the videos among files that are episodes,
// not samples, previews or other extras. names are the show's own names and its
// episodes', whose "sample" does not make a file one.
func EpisodeFileNames(files []Candidate, names ...string) []string {
	var out []string
	for _, c := range files {
		name := filepath.Base(filepath.FromSlash(c.Path))
		if videoExt[candidateExt(c.Path)] && !extraName(c.Path) && !strings.Contains(strings.ToLower(name), "preview") &&
			!isSample(c.Path, releasename.Parse(name, releasename.Hints{Size: c.Size, Show: true}), names...) {
			out = append(out, name)
		}
	}
	return out
}
