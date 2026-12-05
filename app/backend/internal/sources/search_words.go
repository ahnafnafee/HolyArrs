package sources

import (
	"slices"
	"strings"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// wordsParam is the job param that holds the words a person typed for one
// hand search.
const wordsParam = "words"

// CleanSearchWords trims typed search words and says whether they can be
// sent: at least minNameLetters letters or digits and at most maxNameLen
// characters, the same limits the title's other names have.
func CleanSearchWords(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return s, n >= minNameLetters && len([]rune(s)) <= maxNameLen
}

// searchWords is the words a person typed for this search ("" for none).
func searchWords(r *jobs.Run) string {
	w, _ := r.Job.Params[wordsParam].(string)
	w, ok := CleanSearchWords(w)
	if !ok {
		return ""
	}
	return w
}

// withWords makes the typed words one more name of the title for this
// search only, so the Releases found under them are judged as the title's.
// Nothing is saved.
func withWords(ti *mediafiles.Title, words string) {
	if words != "" {
		ti.Aliases = append(slices.Clone(ti.Aliases), words)
	}
}

// pinWords sends the typed words instead of the title: no other names, no
// year and no ids, so every Source searches by exactly those words. A show
// keeps its season and episode.
func pinWords(q *Query, words string) {
	if words == "" {
		return
	}
	q.Title, q.Aliases, q.other, q.Year = words, nil, nameAsk{}, 0
	q.IMDb, q.TMDb, q.TVDB, q.TVMaze = "", 0, 0, 0
}
