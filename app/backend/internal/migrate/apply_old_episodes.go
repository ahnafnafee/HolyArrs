package migrate

import (
	"fmt"
	"log/slog"
	"path/filepath"
)

// placeByOldEpisodes ties a show's files by the old app's episode list: it
// knows which episodes each file holds, and the details source here may
// number them otherwise. fresh is a show this import brought in.
func (r *run) placeByOldEpisodes(id, lfID int64, t *TitlePlan, fresh bool) (placed, freed int) {
	if t.Kind != "show" || lfID == 0 {
		return 0, 0
	}
	placed, freed, err := r.m.Library.PlaceByOldEpisodes(r.ctx, id, lfID, t.Folder, t.OldEpisodes, fresh, r.by)
	if err != nil {
		slog.Warn("import: files not matched by the old app's episode list", "title", id, "error", err)
	}
	return placed, freed
}

// placedWords is the report's note on files placed and let go.
func placedWords(placed, freed int) string {
	d := ""
	if placed > 0 {
		d += fmt.Sprintf("; %d files were placed by their air day and name", placed)
	}
	if freed > 0 {
		d += fmt.Sprintf("; %d files are on other episodes here than in the old app and wait in Leftovers", freed)
	}
	return d
}

// placeWaiting places the waiting files of a show already here, in the
// folder the old app has for it.
func (r *run) placeWaiting(id int64, t *TitlePlan) string {
	return placedWords(r.placeByOldEpisodes(id, r.folderAt(filepath.Clean(filepath.FromSlash(t.Library))), t, false)) + r.aliasNote(id, t)
}

// aliasNote gives the episodes of a show the numbers the old app gave them,
// where its list and the source here agree on which episode is which, and
// says in the report what was made. A show with no list, or a failed write,
// comes over as it would have: the numbers here stand alone.
func (r *run) aliasNote(id int64, t *TitlePlan) string {
	if t.Kind != "show" || len(t.numbering) == 0 || r.dry {
		return ""
	}
	rep, err := r.m.Library.SetEpisodeAliases(r.ctx, id, t.numbering, r.by)
	if err != nil {
		slog.Warn("import: the old app's episode numbers were not kept", "title", id, "error", err)
		return ""
	}
	return rep.Note()
}
