package importer

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// namesAnother says a file's own name gives another episode than its number,
// and the grabbed release did not say so: it is not the episode that was
// picked. When the release has that name too, it was picked knowing it.
func (t ShowTarget) namesAnother(p releasename.Result, found []mediafiles.EpisodeRef) bool {
	if len(found) != 1 || !mediafiles.ByName(p, found[0]) {
		return false
	}
	rel := releasename.Parse(t.ReleaseName, releasename.Hints{Show: true})
	return rel.Show == nil || releasename.PlainTitle(rel.Show.Name) != releasename.PlainTitle(p.Show.Name)
}
