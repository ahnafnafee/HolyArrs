package library

import (
	"path"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// tidyKept is what Tidy leaves where it is: every file a movie in the Library
// owns and, by folder, the title and year of those movies. The import page
// counts with it too, so it never offers a tidy of movies that would stay.
type tidyKept struct {
	fold   bool
	paths  map[string]bool
	movies map[string]map[string]bool
}

// keepMovies sorts the owned paths by folder once, so a big Library costs
// one pass, not one for each of its folders. loose is what looseKnown lists: a
// movie without a folder keeps its file also while that is only a note.
func keepMovies(owned map[string]mediafiles.AdoptedFileOwner, loose map[string]int64, fold bool) tidyKept {
	k := tidyKept{fold, make(map[string]bool, len(owned)), map[string]map[string]bool{}}
	add := func(p string) {
		p = k.key(p)
		k.paths[p] = true
		if movie := movieKey(p); movie != "" {
			dir := path.Dir(p)
			if k.movies[dir] == nil {
				k.movies[dir] = map[string]bool{}
			}
			k.movies[dir][movie] = true
		}
	}
	for p := range owned {
		add(p)
	}
	for p := range loose {
		add(p)
	}
	return k
}

// key is a path as the disk compares it. An accent is one letter here,
// however the disk or the record writes it.
func (k tidyKept) key(rel string) string { return norm.NFC.String(FolderKey(rel, k.fold)) }

// holds says a video stays: a movie in the Library owns it, or it is another
// copy, part, trailer or sample of that movie in the same folder.
func (k tidyKept) holds(rel string) bool {
	rel = k.key(rel)
	return k.paths[rel] || k.movies[path.Dir(rel)][movieKey(rel)]
}

// movieKey is the title and year in a file's name, or "" with no year.
func movieKey(rel string) string {
	name, year := FolderName(strings.TrimSuffix(path.Base(rel), path.Ext(rel)))
	if year == 0 {
		return ""
	}
	return strings.ToLower(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '.' || r == '_' }), " ")) + "|" + strconv.Itoa(year)
}
