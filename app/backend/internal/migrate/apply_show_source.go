package migrate

import (
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// later is a title to try again, and its line in the report.
type later struct {
	it   Item
	line int
}

// maxTVDBTries is how often a show waits for TheTVDB (the metadata server has
// an hourly allowance for it) before it comes in on the default source.
const maxTVDBTries = 4

// giveUpTVDB is the lines still kept out only because TheTVDB is busy, when
// the waits of the move are over: tried once more, those shows come in on the
// default source.
func (r *run) giveUpTVDB(left []later) []later {
	r.tvdbOver = true
	return slices.DeleteFunc(left, func(l later) bool { return l.it.Title == nil || r.tvdbTries[l.it.Title.ID] == 0 })
}

// sourceWithFiles is the details source a show whose files are here comes in
// on, "" for this server's default. Sonarr names files, and asks for releases,
// by TheTVDB's numbers. Where the default source gives some of those numbers
// to other episodes, the show follows TheTVDB, so that a number means one
// episode everywhere. It does so only when TheTVDB's answer is the list Sonarr
// had, names included: the metadata server gives some shows' names in their
// original language only. An error is the metadata server being busy: the show
// is tried again later (noWait), and at last comes in on the default source.
func (r *run) sourceWithFiles(id string, t *TitlePlan) (string, error) {
	if !strings.HasPrefix(id, "tvdb:") || len(t.numbering) == 0 || r.importSource(id, "") != "tvdb" {
		return "", nil
	}
	defs, err := library.ReadShowDefaults(r.ctx, r.m.Store.Read())
	if err != nil || defs.Source == "tvdb" {
		return "", nil
	}
	svc := shows.New(r.m.Library)
	here, err := svc.LookupShow(r.ctx, id, defs.Source)
	if err != nil || here.Source == "tvdb" || !library.NumbersDiffer(shows.ListedEpisodes(here), t.numbering, r.m.now().Format("2006-01-02")) {
		return "", nil // adopting asks the same and reports an error itself
	}
	there, err := svc.LookupShow(r.ctx, id, "tvdb")
	if err != nil {
		if r.noWait && !r.tvdbOver && library.AdoptWaitable(err) && r.tvdbTries[t.ID] < maxTVDBTries {
			if r.tvdbTries == nil {
				r.tvdbTries = map[string]int{}
			}
			r.tvdbTries[t.ID]++
			return "", err
		}
		return "", nil
	}
	if there.Source != "tvdb" || !library.ListAgrees(shows.ListedEpisodes(there), t.numbering) {
		return "", nil
	}
	return "tvdb", nil
}
