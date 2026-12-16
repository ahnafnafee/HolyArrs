package library

import (
	"context"
	"fmt"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// deleteTitles answers the added-up plan of deleting several titles (apply
// false, the default) or carries it out. Once applied it finishes even if
// the person closes the page.
func (h *OrganiseHandlers) deleteTitles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
		RemoveChoice
		Apply bool `json:"apply"`
	}
	if !webserver.Decode(w, r, &body, `send {"ids": [<title id>, ...], "delete_files": false, "never_add": false, "apply": false} to see the plan, then "apply": true`) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > BulkMax {
		webserver.Fail(w, http.StatusBadRequest, fmt.Sprintf("send 1 to %d ids", BulkMax))
		return
	}
	ctx := r.Context()
	if body.Apply {
		ctx = context.WithoutCancel(ctx)
	}
	out, err := h.Lib.RemoveMany(ctx, body.IDs, body.RemoveChoice, body.Apply, h.actor(r))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// relinkSuggest answers, for the chosen titles, the copies whose files are
// missing and the folders they may have been renamed to.
func (h *OrganiseHandlers) relinkSuggest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if !webserver.Decode(w, r, &body, `send {"ids": [<title id>, ...]}`) {
		return
	}
	if len(body.IDs) == 0 || len(body.IDs) > BulkMax {
		webserver.Fail(w, http.StatusBadRequest, fmt.Sprintf("send 1 to %d ids", BulkMax))
		return
	}
	out, fine, err := h.Lib.RelinkSuggest(r.Context(), body.IDs)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"copies": out, "fine": fine})
}

// relinkTitles points each chosen copy at its folder and scans it again.
// It finishes even if the person closes the page.
func (h *OrganiseHandlers) relinkTitles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Links []RelinkChoice `json:"links"`
	}
	if !webserver.Decode(w, r, &body, `send {"links": [{"title_id": <id>, "version_id": <id>, "folder": "<folder name>"}, ...]}`) {
		return
	}
	if len(body.Links) == 0 || len(body.Links) > BulkMax {
		webserver.Fail(w, http.StatusBadRequest, fmt.Sprintf("send 1 to %d links", BulkMax))
		return
	}
	for _, l := range body.Links {
		if l.TitleID <= 0 || l.VersionID <= 0 || l.Folder == "" {
			webserver.Fail(w, http.StatusBadRequest, "every link needs title_id, version_id and folder")
			return
		}
	}
	out := h.Lib.RelinkMany(context.WithoutCancel(r.Context()), body.Links, h.actor(r))
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"results": out})
}
