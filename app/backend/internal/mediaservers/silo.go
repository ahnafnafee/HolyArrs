package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Silo is reached on its own API, at the address its web app answers on.
// Its Jellyfin-style routes listen on another port that the owner may turn
// off, so HolyArrs never relies on them. Scans need a full-access key: Silo
// has no scope for them yet. Silo is still before its first stable release,
// so it is offered as a preview.

// isVideoOnly says m holds films and shows only, so it never hears of music.
func isVideoOnly(m domain.MediaServer) bool { return m.Kind == "silo" }

// siloTest asks Silo's public system info, which says the API is Silo's,
// then the scan capabilities, which take an admin key, then whether its
// libraries hold the Library folders it is told about.
func (l *Linker) siloTest(ctx context.Context, m domain.MediaServer) (string, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/api/v2/system/info", nil)
	if err != nil {
		if doctor.Of(err) == doctor.NotFound {
			// Jellyfin, Emby or Silo's own Jellyfin-style port: no /api/v2.
			return "", doctor.Mark(doctor.WrongApp, nil)
		}
		return "", err
	}
	var info struct {
		ServerVersion string `json:"server_version"`
		APIMajor      int    `json:"api_major"`
	}
	if json.Unmarshal(b, &info) != nil || info.APIMajor != 2 {
		return "", doctor.Mark(doctor.WrongApp, nil)
	}
	if _, err := l.do(ctx, m, http.MethodGet, "/api/v2/scan/capabilities", nil); err != nil {
		return "", err
	}
	if missing := l.siloMissing(ctx, m); len(missing) > 0 {
		return "", doctor.Mark(doctor.Folder, errors.New(doctor.FolderLine(missing...)))
	}
	v := strings.TrimSpace(info.ServerVersion)
	if v == "" || v == "unavailable" {
		return "Silo", nil
	}
	return "Silo " + v, nil
}

// siloScanBody is one scan request: a library, or a folder Silo places in
// its library itself.
type siloScanBody struct {
	LibraryID string `json:"library_id,omitempty"`
	Path      string `json:"path,omitempty"`
}

func (l *Linker) siloStartScan(ctx context.Context, m domain.MediaServer, body siloScanBody) error {
	b, _ := json.Marshal(body)
	_, err := l.do(ctx, m, http.MethodPost, "/api/v2/scan", b)
	return err
}

// A server can echo credentials even in a short identifier. Only keep
// known codes, never a free-form message or an echoed path.
func siloScanCode(body []byte) string {
	var reply struct {
		Code string `json:"error_code"`
	}
	if json.Unmarshal(body, &reply) == nil && reply.Code == "malformed_request" {
		return reply.Code
	}
	return ""
}

type siloScanFailure struct {
	error
	folder, change string
}

func (e *siloScanFailure) Unwrap() error { return e.error }

// failLine is the line kept on the server for err. Silo refuses a folder in
// none of its libraries, or not on its disk, with a bare 400: that line names
// the folder.
func failLine(err error) string {
	var scan *siloScanFailure
	var reply *serverReply
	if errors.As(err, &scan) && scan.folder != "" && errors.As(err, &reply) && reply.status == http.StatusBadRequest && doctor.Of(err) == doctor.Unknown {
		return doctor.FolderLine(scan.folder)
	}
	return err.Error()
}

// siloMissing lists the movie and show Library folders, as Silo would see
// them, that no Silo library holds: a scan of a title in them is refused. It
// says nothing when Silo is told of no changes or lists no libraries, nor
// during first-run setup, which has no path pairs to fix it with.
func (l *Linker) siloMissing(ctx context.Context, m domain.MediaServer) []string {
	if !m.Enabled || !m.OnImport && !m.OnRename && !m.OnDelete || !accounts.FirstRunDone(ctx, l.Store.Read()) {
		return nil
	}
	items, err := l.siloAllLibraries(ctx, m)
	if err != nil {
		return nil
	}
	clean := func(p string) string { return strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/") + "/" }
	var roots []string
	for _, it := range items {
		for _, p := range it.Paths {
			if p != "" {
				roots = append(roots, clean(p))
			}
		}
	}
	if len(roots) == 0 {
		return nil
	}
	folders, err := database.Select[mediafiles.LibraryFolder](ctx, l.Store.Read(), "library_folders", "kind IN ('movie', 'show') AND stand_in = 0 AND look_only = 0 ORDER BY id")
	if err != nil {
		return nil
	}
	pairs := append([]domain.MediaServerPath{{PathFrom: m.PathFrom}}, m.ExtraPathMappings...)
	var missing []string
	for _, f := range folders {
		// Pairs for folders inside it: its titles go by those, not by its root.
		if slices.ContainsFunc(pairs, func(r domain.MediaServerPath) bool {
			return len(clean(r.PathFrom)) > len(clean(f.Path)) && strings.HasPrefix(clean(r.PathFrom), clean(f.Path))
		}) {
			continue
		}
		p := MapPath(m, f.Path)
		// Silo may also split one Library folder over several libraries.
		held := slices.ContainsFunc(roots, func(r string) bool {
			return strings.HasPrefix(clean(p), r) || strings.HasPrefix(r, clean(p))
		})
		if !held && !strings.Contains(p, "://") && !slices.Contains(missing, p) {
			missing = append(missing, p)
		}
	}
	return missing
}

// siloTell scans each changed folder. A deleted folder is gone from disk,
// which Silo refuses to scan, so its parent is scanned instead and Silo
// drops what went missing. A flat Library folder's root still exists, so it
// is scanned itself. Every folder is tried; the first refusal is
// returned so a wrong path map shows on the server.
func (l *Linker) siloTell(ctx context.Context, m domain.MediaServer, us []Update) error {
	seen := map[string]bool{}
	var first error
	for _, u := range us {
		p := u.Path
		if (u.Change == Deleted || u.Left) && !u.Flat { // a flat root is not gone, only a file in it
			p = path.Dir(strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/"))
		}
		// A bare drive ("D:") or the root would scan everything.
		if p == "" || p == "." || p == "/" || (len(p) == 2 && p[1] == ':') || seen[p] {
			continue
		}
		seen[p] = true
		if err := l.siloStartScan(ctx, m, siloScanBody{Path: p}); err != nil {
			if first == nil {
				// A mistaken URL in a path mapping may contain a sign-in.
				// Check the original because path.Dir collapses the double slash.
				folder := p
				if strings.Contains(u.Path, "://") {
					folder = ""
				}
				first = &siloScanFailure{error: err, folder: folder, change: u.Change}
			}
			if ctx.Err() != nil {
				break
			}
		}
	}
	return first
}

// siloLibraries lists Silo's switched-on film and show libraries. Mixed
// libraries are left out, since a library here is a movie or a show one;
// their folders still hear of changes, as a scan names the folder.
func (l *Linker) siloLibraries(ctx context.Context, m domain.MediaServer) ([]Library, error) {
	items, err := l.siloAllLibraries(ctx, m)
	if err != nil {
		return nil, err
	}
	libs := []Library{}
	for _, it := range items {
		kind := map[string]string{"movies": "movie", "series": "show"}[strings.ToLower(it.Type)]
		if kind == "" || it.ID == "" || !it.Enabled {
			continue
		}
		paths := it.Paths
		if paths == nil {
			paths = []string{}
		}
		libs = append(libs, Library{Key: it.ID, Title: it.Name, Kind: kind, Paths: paths})
	}
	return libs, nil
}

// siloLibrary is one library as Silo lists it, of any type, on or off.
type siloLibrary struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Paths   []string `json:"paths"`
	Enabled bool     `json:"enabled"`
}

func (l *Linker) siloAllLibraries(ctx context.Context, m domain.MediaServer) ([]siloLibrary, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/api/v2/libraries", nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Items []siloLibrary `json:"items"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, errors.New("the server did not list its libraries")
	}
	return out.Items, nil
}

// siloScan asks Silo to look through the picked libraries again.
func (l *Linker) siloScan(ctx context.Context, m domain.MediaServer, keys []string) error {
	for _, k := range keys {
		if err := l.siloStartScan(ctx, m, siloScanBody{LibraryID: k}); err != nil {
			return err
		}
	}
	return nil
}

// siloAccount is one Silo account, as its admin list gives it.
type siloAccount struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Enabled  bool   `json:"enabled"`
}

// siloAccounts reads every account on Silo, a page of 200 at a time. An
// empty list is an error: Silo always has at least its admin.
func (l *Linker) siloAccounts(ctx context.Context, m domain.MediaServer) ([]siloAccount, error) {
	var out []siloAccount
	cursor := ""
	for pages := 0; ; pages++ {
		// A server that keeps saying "more" without moving on stops here.
		if pages > maxUsers/200+1 {
			return nil, errors.New("the server listed too many people to check")
		}
		q := url.Values{"limit": {"200"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		b, err := l.do(ctx, m, http.MethodGet, "/api/v2/admin/users?"+q.Encode(), nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items []siloAccount `json:"items"`
			Page  *struct {
				NextCursor string `json:"next_cursor"`
				HasMore    bool   `json:"has_more"`
			} `json:"page"`
		}
		if json.Unmarshal(b, &page) != nil || page.Items == nil {
			return nil, errors.New("the server's answer was not a user list")
		}
		for _, a := range page.Items {
			if a.ID != "" {
				out = append(out, a)
			}
		}
		if len(out) > maxUsers {
			return nil, errors.New("the server listed too many people to check")
		}
		if page.Page == nil || !page.Page.HasMore || page.Page.NextCursor == "" || page.Page.NextCursor == cursor {
			break
		}
		cursor = page.Page.NextCursor
	}
	if len(out) == 0 {
		return nil, errors.New("the server listed nobody")
	}
	return out, nil
}
