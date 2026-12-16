package sources

import (
	"errors"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// chooseRelease sends a Release a person picked. Body (optional):
// {"force": bool, "slot_id": int, "slot_ids": [int]}; slot_ids keeps a pack to those Slots.
func (h *Handlers) chooseRelease(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Force   bool    `json:"force"`
		SlotID  int64   `json:"slot_id"`
		SlotIDs []int64 `json:"slot_ids"`
	}
	if !webserver.DecodeOptional(w, r, &in, `body is {"force": bool, "slot_id": int, "slot_ids": [int]}, all optional`) {
		return
	}
	var ch Choice
	var err error
	if len(in.SlotIDs) > 0 {
		ch, err = h.search().ChooseFor(r.Context(), id, in.SlotIDs, in.Force, actorOf(r))
	} else {
		ch, err = h.search().Choose(r.Context(), id, in.SlotID, in.Force, actorOf(r))
	}
	if err != nil {
		SearchError(w, err)
		return
	}
	h.search().waitSend(r.Context(), &ch)
	webserver.WriteJSON(w, http.StatusOK, ch)
}

// turnDownRelease puts a Release on the Turned down list. Body (optional):
// {"reason": text, "slot_id": int, "block_group": bool}; block_group
// also blocks the release group in the Pick rules its Slots use.
func (h *Handlers) turnDownRelease(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Reason     string `json:"reason"`
		SlotID     int64  `json:"slot_id"`
		BlockGroup bool   `json:"block_group"`
	}
	if !webserver.DecodeOptional(w, r, &in, `body is {"reason": text, "slot_id": int, "block_group": bool}, all optional`) {
		return
	}
	if len(in.Reason) > 500 {
		webserver.Fail(w, http.StatusBadRequest, "reason is at most 500 characters")
		return
	}
	if in.BlockGroup {
		// The group is blocked first, so a name with no group turns nothing down.
		if _, err := h.search().BlockGroup(r.Context(), id, in.SlotID, actorOf(r)); errors.Is(err, ErrNoGroup) {
			webserver.Fail(w, http.StatusBadRequest, "This release name shows no release group to block.")
			return
		} else if err != nil {
			SearchError(w, err)
			return
		}
	}
	if err := h.search().TurnDownFor(r.Context(), id, in.SlotID, strings.TrimSpace(in.Reason), actorOf(r)); err != nil {
		SearchError(w, err)
		return
	}
	var rel domain.Release
	if err := database.Get(r.Context(), h.Store.Read(), "releases", id, &rel); err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	v := []ReleaseView{releaseView(rel)}
	h.named(r.Context(), v)
	h.localTitles(r, v)
	webserver.WriteJSON(w, http.StatusOK, v[0])
}

func (h *Handlers) listState(state string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, off := queryPage(r, 50)
		list, total, err := h.search().List(r.Context(), state, n, off)
		if err != nil {
			webserver.Internal(w, "sources", err)
			return
		}
		out := make([]ReleaseView, 0, len(list))
		for _, x := range list {
			out = append(out, releaseView(x.Release))
		}
		h.named(r.Context(), out)
		h.localTitles(r, out)
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"releases": out, "total": total, "limit": n, "offset": off})
	}
}

func (h *Handlers) removeFrom(state string, one bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id int64
		if one {
			var ok bool
			if id, ok = pathID(w, r); !ok {
				return
			}
		}
		var n int
		var err error
		if state == "held" {
			n, err = h.search().RemoveHeld(r.Context(), id, actorOf(r))
		} else {
			n, err = h.search().RemoveTurnedDown(r.Context(), id, actorOf(r))
		}
		if err != nil {
			SearchError(w, err)
			return
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"removed": n})
	}
}
