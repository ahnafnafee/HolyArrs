package downloads

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ReleaseFile is one file inside a torrent, as its .torrent lists it.
type ReleaseFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// ReleaseFiles is what Choose a release shows when a torrent's file list is
// opened. With no list, Reason says why: usenet, magnet, grab_limit,
// key_changed, unreadable or not_torrent.
type ReleaseFiles struct {
	Files []ReleaseFile `json:"files"`
	// Total counts every file; Files stops at releaseFilesMax.
	Total  int    `json:"total"`
	Reason string `json:"reason,omitempty"`
}

// releaseFilesMax caps the files sent to the screen; a pack of thousands of
// pictures still shows its biggest files and the total.
const releaseFilesMax = 500

var errNotTorrent = errors.New("not a torrent")

// torrentFileList reads the files a .torrent holds, biggest first: v1 lists
// (one file or many) and v2 file trees alike.
func torrentFileList(b []byte) ([]ReleaseFile, error) {
	v, end, err := bdecode(b, 0, 0)
	if err != nil || v.kind != 'd' || end > len(b) {
		return nil, errNotTorrent
	}
	info, ok := dictLookup(v, "info")
	if !ok || info.kind != 'd' {
		return nil, errNotTorrent
	}
	var out []ReleaseFile
	if files, ok := dictLookup(info, "files"); ok && files.kind == 'l' {
		for _, f := range files.l {
			// BEP 47 padding files are filler, not part of the release.
			if a, ok := dictLookup(f, "attr"); ok && a.kind == 's' && strings.ContainsRune(string(a.s), 'p') {
				continue
			}
			n, _ := dictLookup(f, "length")
			p, ok := dictLookup(f, "path.utf-8")
			if !ok {
				p, _ = dictLookup(f, "path")
			}
			var parts []string
			for _, x := range p.l {
				if x.kind == 's' {
					parts = append(parts, string(x.s))
				}
			}
			if len(parts) == 0 || parts[0] == ".pad" || n.kind != 'i' || n.i < 0 {
				continue
			}
			out = append(out, ReleaseFile{Path: cleanFilePath(strings.Join(parts, "/")), Size: n.i})
		}
	} else if tree, ok := dictLookup(info, "file tree"); ok && tree.kind == 'd' {
		walkFileTree(tree, "", 0, &out)
	} else if n, ok := dictLookup(info, "length"); ok && n.kind == 'i' && n.i >= 0 {
		name, _ := dictLookup(info, "name.utf-8")
		if name.kind != 's' {
			name, _ = dictLookup(info, "name")
		}
		out = append(out, ReleaseFile{Path: cleanFilePath(string(name.s)), Size: n.i})
	}
	if len(out) == 0 {
		return nil, errNotTorrent
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out, nil
}

// walkFileTree reads a v2 "file tree": folders are dictionaries and a file
// is a dictionary whose "" key holds its length.
func walkFileTree(v bval, dir string, depth int, out *[]ReleaseFile) {
	if depth > 30 {
		return
	}
	for _, kv := range v.d {
		if kv.val.kind != 'd' {
			continue
		}
		name := string(kv.key)
		if name == "" {
			if n, ok := dictLookup(kv.val, "length"); ok && n.kind == 'i' && n.i >= 0 && dir != "" {
				*out = append(*out, ReleaseFile{Path: cleanFilePath(dir), Size: n.i})
			}
			continue
		}
		p := name
		if dir != "" {
			p = dir + "/" + name
		}
		walkFileTree(kv.val, p, depth+1, out)
	}
}

func dictLookup(v bval, key string) (bval, bool) {
	for _, kv := range v.d {
		if string(kv.key) == key {
			return kv.val, true
		}
	}
	return bval{}, false
}

// cleanFilePath keeps a name readable on screen: valid UTF-8, no control
// characters and no direction marks that could make "x‮vkm.exe" read as
// a video.
func cleanFilePath(s string) string {
	s = strings.ToValidUTF8(s, "�")
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200e || r == 0x200f {
			return -1
		}
		return r
	}, s)
}

// ReleaseFiles reads a stored torrent Release's file list from its
// .torrent, as ReleaseFilesOf does.
func (m *Manager) ReleaseFiles(ctx context.Context, id int64) (ReleaseFiles, error) {
	var rel domain.Release
	if err := database.Get(ctx, m.Store.Read(), "releases", id, &rel); err != nil {
		return ReleaseFiles{}, err
	}
	return m.ReleaseFilesOf(ctx, rel)
}

// ReleaseFilesOf reads a torrent Release's file list from its .torrent, the
// same way a pick fetches it (the Source's key, cookie, proxy and network
// rules). The Release need not be stored: a release check's are not.
// Nothing is sent to a Downloader and nothing is stored.
func (m *Manager) ReleaseFilesOf(ctx context.Context, rel domain.Release) (ReleaseFiles, error) {
	none := func(why string) (ReleaseFiles, error) { return ReleaseFiles{Files: []ReleaseFile{}, Reason: why}, nil }
	if rel.Protocol != "torrent" {
		return none("usenet")
	}
	var src domain.Source
	if err := database.Get(ctx, m.Store.Read(), "sources", rel.SourceID, &src); err != nil {
		return none("unreadable")
	}
	if src.Limits.GrabsPerWindow > 0 {
		// Reading the file counts as a grab on such a site.
		return none("grab_limit")
	}
	link := rel.LinkRef
	if m.Link != nil {
		l, err := m.Link(ctx, rel)
		if err != nil {
			return none("key_changed")
		}
		link = l
	}
	if strings.HasPrefix(link, "magnet:") {
		return none("magnet")
	}
	var hdr http.Header
	if m.SourceHeader != nil {
		h, err := m.SourceHeader(ctx, src)
		if err != nil {
			return none("unreadable")
		}
		hdr = sourceHeaderFor(src.URL, link, h)
	}
	var rt http.RoundTripper
	if src.ProxyURL != "" || strings.HasPrefix(src.URL, "plugin://") {
		if m.SourceTransport == nil {
			return none("unreadable")
		}
		t, err := m.SourceTransport(ctx, src)
		if err != nil {
			return none("unreadable")
		}
		rt = t
	}
	file, magnet, err := fetchGrabLinkHeader(ctx, link, torrentFetchMax, rt, sourceLocalHost(src.URL, src.AllowLocal), hdr)
	if err != nil {
		if ctx.Err() != nil {
			return ReleaseFiles{}, ctx.Err()
		}
		return none("unreadable")
	}
	if magnet != "" {
		return none("magnet")
	}
	files, err := torrentFileList(file)
	if err != nil {
		return none("not_torrent")
	}
	out := ReleaseFiles{Files: files, Total: len(files)}
	if len(out.Files) > releaseFilesMax {
		out.Files = out.Files[:releaseFilesMax]
	}
	return out, nil
}

// releaseFiles answers GET /api/v1/release-files/{id}.
func (a *Web) releaseFiles(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return
	}
	out, err := a.Manager().ReleaseFiles(r.Context(), id)
	if r.Context().Err() != nil {
		return // the sheet was closed
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, database.ErrNotFound) {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}
