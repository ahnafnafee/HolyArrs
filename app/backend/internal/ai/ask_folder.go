package ai

import (
	"net/http"
	"path"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// libraryFolder is one Library folder as the AI tools show it.
type libraryFolder struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	FreeSpace int64  `json:"free_space"`
}

// addFolders reads the Library folders titles can be added to (look-only
// folders are left out), of kind when kind is not "".
func (h *Handlers) addFolders(r *http.Request, who webserver.Caller, kind string) ([]libraryFolder, error) {
	v, err := h.read(r, who, "/api/v1/library-folders")
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	list, _ := m["library_folders"].([]any)
	out := []libraryFolder{}
	for _, x := range list {
		f, _ := x.(map[string]any)
		if f == nil || f["look_only"] == true {
			continue
		}
		k, _ := f["kind"].(string)
		if kind != "" && k != kind {
			continue
		}
		id, _ := f["id"].(float64)
		p, _ := f["path"].(string)
		name, _ := f["label"].(string)
		if strings.TrimSpace(name) == "" {
			name = path.Base(strings.ReplaceAll(strings.TrimRight(p, `/\`), `\`, "/"))
		}
		free, _ := f["free_space"].(float64)
		out = append(out, libraryFolder{ID: int64(id), Name: name, Kind: k, Path: p, FreeSpace: int64(free)})
	}
	return out, nil
}

// toolLibraryFolders lists the Library folders an ask_for_title call may
// choose with library_folder_id.
func toolLibraryFolders(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	kind := str(args, "kind")
	if kind != "" && kind != "movie" && kind != "show" && kind != "music" {
		return nil, failure{"kind is movie, show or music"}
	}
	fs, err := h.addFolders(r, who, kind)
	if err != nil {
		return nil, err
	}
	return map[string]any{"library_folders": fs, "note": "Pass an id as library_folder_id to ask_for_title for a title of the same kind. Leave it out for the usual folder."}, nil
}

// askFolderPick reads ask_for_title's library_folder_id: 0 when none was
// sent, else a folder of kind the caller may choose, and its name.
func (h *Handlers) askFolderPick(r *http.Request, who webserver.Caller, args map[string]any, kind string) (int64, string, error) {
	raw, sent := args["library_folder_id"]
	if !sent || raw == nil {
		return 0, "", nil
	}
	n, ok := raw.(float64)
	if !ok || n < 1 || n != float64(int64(n)) {
		return 0, "", failure{"library_folder_id is a folder id from library_folders, like 2"}
	}
	if !who.Has(webserver.PermManageLibrary) {
		return 0, "", failure{"choosing a Library folder needs the manage library permission; ask without library_folder_id"}
	}
	fs, err := h.addFolders(r, who, kind)
	if err != nil {
		return 0, "", err
	}
	for _, f := range fs {
		if f.ID == int64(n) {
			return f.ID, f.Name, nil
		}
	}
	return 0, "", failure{"there is no " + kind + " Library folder " + str(args, "library_folder_id") + " to add to; call library_folders for the list"}
}
