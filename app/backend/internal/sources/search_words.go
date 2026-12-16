package sources

import (
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// wordsParam is the job param that holds the words a person typed for one
// hand search.
const wordsParam = "words"

// searchWords is the words a person typed for this search ("" for none).
func searchWords(r *jobs.Run) string {
	w, _ := r.Job.Params[wordsParam].(string)
	w, ok := mediafiles.CleanSearchWords(w)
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

// askSaved runs one extra search for each of the words saved on the title,
// sending them instead of the title as a hand search for them does. A hand
// search with typed words sends only those.
func askSaved(ti mediafiles.Title, q Query, typed string, ask func(Query) error) error {
	if typed != "" {
		return nil
	}
	for _, w := range ti.SearchWords {
		if strings.EqualFold(w, q.Title) {
			continue
		}
		x := q
		pinWords(&x, w)
		if err := ask(x); err != nil {
			return err
		}
	}
	return nil
}
