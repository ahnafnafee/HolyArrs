package mediafiles

import (
	"net/http"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// libraryStats answers the Library's files by fact for the kinds whose part is on.
func (h *Handlers) libraryStats(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("bucket") {
		h.libraryStatFiles(w, r)
		return
	}
	st, err := LibraryStatsOf(r.Context(), h.Store, h.KindShown)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, st)
}

func (h *Handlers) libraryStatFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	value, kindName, factKey := q.Get("bucket"), q.Get("kind"), q.Get("fact")
	kindIndex := slices.IndexFunc(statKinds, func(k struct{ title, name string }) bool { return k.name == kindName })
	factIndex := slices.IndexFunc(statFacts, func(f statFact) bool { return f.key == factKey })
	after, err := libraryCopyInt(r, "after", 0)
	if err != nil || kindIndex < 0 || factIndex < 0 || !statValue.MatchString(value) {
		webserver.Fail(w, http.StatusBadRequest, "no such page")
		return
	}
	kind, fact := statKinds[kindIndex].title, statFacts[factIndex]
	if (h.KindShown != nil && !h.KindShown(kind)) || (fact.video && kind == "artist") {
		webserver.Fail(w, http.StatusBadRequest, "that part is off")
		return
	}
	page, err := libraryStatFiles(r.Context(), h.Store, kind, fact, value, int64(after))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, page)
}
