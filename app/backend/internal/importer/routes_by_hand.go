package importer

import (
	"context"
	"errors"
	"net/http"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Deps is what the import-by-hand routes need.
type Deps struct {
	Store *database.Store
	// SavePath is the downloads folder imports may read from.
	SavePath string
	// Live gets the import events; nil for none.
	Live Publisher
	// PluginFolders are the folders the owner granted a plugin; a plugin may
	// scan, browse and import only inside them. Nil grants none.
	PluginFolders func(plugin string) []string
	// OnImported runs for a download once files placed by hand leave nothing
	// of it waiting; nil for none.
	OnImported func(ctx context.Context, downloadID int64)
}

// Handlers serve Import files by hand: scan a folder for
// videos with a guess of each, then import the chosen files.
type Handlers struct {
	Deps
}

// Routes registers the import-by-hand routes and the import folders setting.
func (h *Handlers) Routes(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/manual-import/scan", h.scanByHand)
	m.HandleFunc("POST /api/v1/manual-import", h.importByHand)
	m.HandleFunc("POST /api/v1/manual-import/folders", h.browseByHand)
	m.HandleFunc("GET /api/v1/settings/import-folders", h.getImportFolders)
	m.HandleFunc("PUT /api/v1/settings/import-folders", h.putImportFolders)
	m.HandleFunc("GET /api/v1/settings/side-files", h.getSideFiles)
	m.HandleFunc("PUT /api/v1/settings/side-files", h.putSideFiles)
}

func (h *Handlers) byHandImporter() *Importer {
	return &Importer{Store: h.Store, SavePath: h.SavePath, Live: h.Live, OnImported: h.OnImported}
}

func (h *Handlers) scanByHand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		Link string `json:"link"`
	}
	const want = `send {"path": "<the full path of a folder or file>"} or {"link": "<a MEGA file link>"}`
	if !webserver.Decode(w, r, &body, want) {
		return
	}
	if body.Link != "" {
		if body.Path != "" {
			webserver.Fail(w, http.StatusBadRequest, want)
			return
		}
		h.scanLink(w, r, body.Link)
		return
	}
	if !h.pluginMay(w, r, body.Path) {
		return
	}
	out, err := h.byHandImporter().ScanByHand(r.Context(), body.Path)
	var outside *PlaceError
	if errors.As(err, &outside) || errors.Is(err, ErrByHandPath) {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// browseByHand lists the folders inside one allowed place for the folder
// picker: the owner or an admin signed in with a password or an admin key,
// since it shows what is on the server's disks.
func (h *Handlers) browseByHand(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if !webserver.Decode(w, r, &body, `send {"path": "<a folder>"}, or "" for the import places`) {
		return
	}
	if !h.pluginMay(w, r, body.Path) {
		return
	}
	out, err := h.byHandImporter().BrowseByHand(r.Context(), body.Path)
	var outside *PlaceError
	if errors.As(err, &outside) || errors.Is(err, ErrByHandPath) {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) importByHand(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []ByHandItem `json:"items"`
	}
	const want = `send {"items": [{"path": "<file>", "slot_id": <id>, "mode": "copy"}]}, or "title_id" with "season" and "episode" for a show in place of "slot_id"`
	if !webserver.Decode(w, r, &body, want) {
		return
	}
	if len(body.Items) == 0 || len(body.Items) > 500 {
		webserver.Fail(w, http.StatusBadRequest, "send 1 to 500 files to import")
		return
	}
	for _, it := range body.Items {
		if !h.pluginMay(w, r, it.Path) {
			return
		}
	}
	res, err := h.byHandImporter().ImportByHand(r.Context(), body.Items, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1}))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	placed := 0
	for _, x := range res {
		if x.Outcome == "placed" {
			placed++
		}
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"results": res, "placed": placed})
}

// getImportFolders answers the places files may be imported by hand from:
// the Library folders, the Downloaders' folders and the extra ones.
func (h *Handlers) getImportFolders(w http.ResponseWriter, r *http.Request) {
	ps, err := h.byHandImporter().ByHandPlaces(r.Context())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, struct {
		ByHandPlaces
		LinkImport bool `json:"link_import"`
	}{ps, h.linkImportURL() != "" && webserver.Strong(r.Context())})
}

// putImportFolders saves the extra import folders: the owner or an admin,
// signed in with a password or an admin key, since they widen what import
// by hand may read.
func (h *Handlers) putImportFolders(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var body struct {
		Extra []string  `json:"extra_folders"`
		Watch *[]string `json:"watch_folders"`
	}
	if !webserver.Decode(w, r, &body, `send {"extra_folders": ["/data/imports"], "watch_folders": ["/data/drop"]}, or [] for none`) {
		return
	}
	by := webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1})
	_, err := SaveImportFolders(r.Context(), h.Store, body.Extra, by)
	if err == nil && body.Watch != nil {
		_, err = SaveWatchFolders(r.Context(), h.Store, *body.Watch, by)
	}
	if err != nil {
		if errors.Is(err, ErrImportFolder) {
			webserver.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		webserver.Internal(w, "api", err)
		return
	}
	h.getImportFolders(w, r)
}

// getSideFiles answers whether subtitle files are brought along on import,
// and which file types.
func (h *Handlers) getSideFiles(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, ReadSideFiles(r.Context(), h.Store.Read()))
}

// putSideFiles saves the side files setting.
func (h *Handlers) putSideFiles(w http.ResponseWriter, r *http.Request) {
	if !webserver.RequireStrong(w, r) {
		return
	}
	var body SideFiles
	if !webserver.Decode(w, r, &body, `send {"on": true or false, "types": ["srt"]}`) {
		return
	}
	out, err := SaveSideFiles(r.Context(), h.Store, body, webserver.ActorOr(r, database.Actor{Kind: "user", ID: 1}))
	if errors.Is(err, ErrSideFileTypes) {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}
