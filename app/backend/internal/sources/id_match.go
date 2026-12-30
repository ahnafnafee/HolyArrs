package sources

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// idMatch is the match of a movie release whose name matches no title and that the
// Source's id puts on this one. When the import would refuse a file of that
// name, the release waits for a person to pick it: fetched on its own it would
// only end up in Review.
func idMatch(ti mediafiles.Title, ref *mediafiles.TitleRef, it Item, others []mediafiles.TitleRef) mediafiles.Match {
	if importer.NameImports(it.Title, it.Size, ti, others) {
		return mediafiles.Match{Title: ref, Conf: releasename.Sure, Detail: ref.Name + " by the id the Source gives"}
	}
	return mediafiles.Match{Title: ref, Conf: releasename.Guess, Detail: "the Source's id says it is " + ref.Name + ", but the release name does not"}
}
