package library

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// StorageGroupView is a storage group as the API shows it.
type StorageGroupView struct {
	ID           int64            `json:"id"`
	Name         string           `json:"name"`
	Priority     int              `json:"priority"`
	Strategy     string           `json:"strategy"`
	MinFreeSpace int64            `json:"min_free_space"`
	Enabled      bool             `json:"enabled"`
	FolderIDs    []int64          `json:"library_folder_ids"`
	LastPicked   map[string]int64 `json:"last_picked"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

func storageGroupView(g StorageGroup) StorageGroupView {
	ids, picked := g.FolderIDs, g.LastPicked
	if ids == nil {
		ids = []int64{}
	}
	if picked == nil {
		picked = map[string]int64{}
	}
	return StorageGroupView{ID: g.ID, Name: g.Name, Priority: g.Priority, Strategy: g.Strategy, MinFreeSpace: g.MinFreeSpace,
		Enabled: g.Enabled, FolderIDs: ids, LastPicked: picked, UpdatedAt: g.UpdatedAt}
}

// PlaceView says where a new title of a kind would go now.
type PlaceView struct {
	// Grouped is false when storage groups are off or no turned-on group
	// holds a folder of the kind: new titles go to the first Library folder
	// of the kind.
	Grouped bool           `json:"grouped"`
	Folder  *FolderView    `json:"library_folder,omitempty"`
	Group   string         `json:"group,omitempty"`
	Choices []FolderChoice `json:"choices"`
	Passed  []string       `json:"passed"`
	Error   string         `json:"error,omitempty"`
}

const storageGroupHelp = `send {"name": "Main storage", "priority": 1, "strategy": "most_free", "min_free_space": 0, "enabled": true, "library_folder_ids": [1, 2]}; strategy is most_free, most_free_percent, round_robin or manual`

// storageGroupRoutes registers the storage group routes on m.
func (h *FolderHandlers) storageGroupRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/storage-groups", h.listStorageGroups)
	m.HandleFunc("PUT /api/v1/storage-groups", h.changeStorageGroups)
	m.HandleFunc("POST /api/v1/storage-groups", h.addStorageGroup)
	m.HandleFunc("PUT /api/v1/storage-groups/{id}", h.editStorageGroup)
	m.HandleFunc("DELETE /api/v1/storage-groups/{id}", h.deleteStorageGroup)
	m.HandleFunc("GET /api/v1/storage-groups/place", h.previewPlace)
}

func (h *FolderHandlers) listStorageGroups(w http.ResponseWriter, r *http.Request) {
	gs, err := ListStorageGroups(r.Context(), h.Store.Read())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	out := make([]StorageGroupView, 0, len(gs))
	for _, g := range gs {
		out = append(out, storageGroupView(g))
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"on": StorageGroupsOn(r.Context(), h.Store.Read()), "storage_groups": out, "strategies": Strategies})
}

// changeStorageGroups turns storage groups on or off and sets the order the
// groups are tried in, then answers as the list does.
func (h *FolderHandlers) changeStorageGroups(w http.ResponseWriter, r *http.Request) {
	var c StorageGroupsChange
	if !webserver.Decode(w, r, &c, `send {"on": true} to turn storage groups on, or {"order": [3, 1, 2]} with every group's id, the first tried first`) {
		return
	}
	if err := ChangeStorageGroups(r.Context(), h.Store, c, h.Actor(r)); err != nil {
		h.Fail(w, err)
		return
	}
	h.listStorageGroups(w, r)
}

func (h *FolderHandlers) addStorageGroup(w http.ResponseWriter, r *http.Request) {
	var in StorageGroupInput
	if !webserver.Decode(w, r, &in, storageGroupHelp) {
		return
	}
	g, err := AddStorageGroup(r.Context(), h.Store, in, h.Actor(r))
	if err != nil {
		h.Fail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, storageGroupView(g))
}

func (h *FolderHandlers) editStorageGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in StorageGroupInput
	if !webserver.Decode(w, r, &in, storageGroupHelp) {
		return
	}
	g, err := EditStorageGroup(r.Context(), h.Store, id, in, h.Actor(r))
	if err != nil {
		h.Fail(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, storageGroupView(g))
}

func (h *FolderHandlers) deleteStorageGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := DeleteStorageGroup(r.Context(), h.Store, id); err != nil {
		h.Fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// previewPlace says where a new title of ?kind= (movie, show or music) would
// go now, without moving any round robin on. ?pick_rules_id= is the Pick
// rules the add would ask for: a folder with other rules of its own is passed
// over, as the add itself does.
func (h *FolderHandlers) previewPlace(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if _, ok := folderErrs[kind]; !ok {
		webserver.Fail(w, http.StatusBadRequest, "send ?kind=movie, show or music")
		return
	}
	var rules int64
	if v := q.Get("pick_rules_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			webserver.Fail(w, http.StatusBadRequest, "the Pick rules id must be a number")
			return
		}
		rules = n
	}
	p, err := PlaceNewTitle(r.Context(), h.Store, PlaceRequest{Kind: kind, PickRulesID: rules, DownloadPaths: h.DownloadPaths(r)}, true)
	out := PlaceView{Grouped: p.Used, Group: p.Group, Choices: []FolderChoice{}, Passed: p.Passed}
	if out.Passed == nil {
		out.Passed = []string{}
	}
	var choose *ChooseFolderError
	var none *NoStorageError
	switch {
	case errors.As(err, &choose):
		out.Choices, out.Error = choose.Choices, err.Error()
	case errors.As(err, &none):
		out.Error = err.Error()
	case err != nil:
		webserver.Internal(w, "api", err)
		return
	case p.Used:
		v := folderView(p.Folder)
		out.Folder = &v
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}
