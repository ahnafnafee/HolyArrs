package mediaservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Kodi takes calls over JSON-RPC at /jsonrpc on its web server, with the
// web server's user name and password (basic auth). Like a Subsonic-style
// server it keeps both as one vault secret, the name first, then a new line.
// HolyArrs asks Kodi to scan each new or renamed folder and to clean
// removed ones. It reads Kodi's play counts while watch history is on, and
// writes the watched marks the owner set; never people or labels.

// refreshOnly says m is only told about changed folders: never asked for
// people, watch state, labels or tracks.
func refreshOnly(m domain.MediaServer) bool { return m.Kind == "subsonic" }

// kodiCall sends one JSON-RPC call and returns its result. A refusal from
// Kodi itself comes back in Kodi's words.
func (l *Linker) kodiCall(ctx context.Context, m domain.MediaServer, method string, params any) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	b, err := l.do(ctx, m, http.MethodPost, "/jsonrpc", body)
	if err != nil {
		return nil, err
	}
	var a struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &a) != nil || (a.Result == nil && a.Error == nil) {
		return nil, doctor.Mark(doctor.WrongApp, nil)
	}
	if a.Error != nil {
		return nil, fmt.Errorf("Kodi refused the call: %s", strings.TrimSpace(a.Error.Message))
	}
	return a.Result, nil
}

// kodiDir is a folder as Kodi wants it for a scan or clean: ending with its
// separator.
func kodiDir(p string) string {
	if strings.HasSuffix(p, "/") || strings.HasSuffix(p, `\`) {
		return p
	}
	if strings.Contains(p, `\`) && !strings.Contains(p, "/") {
		return p + `\`
	}
	return p + "/"
}

// kodiParent is the folder that holds dir, with its closing separator; "" when
// dir sits at a root (a bare server, a drive, "/") with no folder to list.
func kodiParent(dir string) string {
	sep := "/"
	if strings.Contains(dir, `\`) && !strings.Contains(dir, "/") {
		sep = `\`
	}
	d := strings.TrimRight(dir, `/\`)
	i := strings.LastIndex(d, sep)
	if i < 0 {
		return ""
	}
	p := d[:i+1]
	if p == sep || p == `\\` || strings.HasSuffix(p, "://") {
		return ""
	}
	return p
}

// kodiRefreshListing has Kodi read a folder again. Kodi keeps its last listing
// of a folder and, asked to scan a folder made since, answers OK and skips it
// as "does not exist". The error is dropped: the scan that follows meets the
// same problem and reports it.
func (l *Linker) kodiRefreshListing(ctx context.Context, m domain.MediaServer, dir string) {
	_, _ = l.kodiCall(ctx, m, "Files.GetDirectory", map[string]any{"directory": dir, "media": "files", "limits": map[string]int{"start": 0, "end": 1}})
}

// kodiContent is the content type a clean names. Without one Kodi cleans a
// folder of nothing and still answers OK.
func kodiContent(kind string) string {
	if kind == "show" {
		return "tvshows"
	}
	return "movies"
}

// kodiTell cleans each renamed or removed folder, so its old entries leave the
// library, then sends one scan for the new or renamed ones.
//
// Kodi takes one library job at a time and drops the rest without a word: a
// scan asked for while it scans or cleans stops that job instead, and a clean
// asked for then is skipped. So each call waits until Kodi is idle, and the
// batch ends with a single scan: of the folder when only one is new, else of
// the whole video library (Kodi skips folders that did not change).
//
// Kodi also answers OK to a scan or clean of a folder outside its sources and
// does nothing, as when HolyArrs and a CoreELEC box see the share under
// different paths and no path map is set. A folder outside Kodi's sources
// counts toward the whole-library scan, and its clean becomes a clean of all
// films or shows, as Sonarr and Radarr do for a title they cannot place.
//
// A show is cleaned from the folder above it: Kodi counts a show's own folder
// as seasons or episodes, which "tvshows" does not match. Music stays out:
// Kodi scans music only as a whole library.
func (l *Linker) kodiTell(ctx context.Context, m domain.MediaServer, us []Update) error {
	var video []Update
	for _, u := range us {
		if u.Kind != "artist" {
			video = append(video, u)
		}
	}
	if len(video) == 0 {
		return nil
	}
	// One batch at a time: two at once would both find Kodi idle and the
	// second scan would stop the first.
	l.kodiMu.Lock()
	defer l.kodiMu.Unlock()
	sources, known := l.kodiSources(ctx, m)
	type clean struct{ dir, content string }
	var cleans []clean
	cleaned := map[clean]bool{}
	var scans []string
	scanAll := false
	for _, u := range video {
		dir := kodiDir(u.Path)
		inside := !known || kodiInSources(dir, sources)
		if u.Change != Created {
			c := clean{content: kodiContent(u.Kind)}
			if inside {
				c.dir = dir
				if parent := kodiParent(dir); u.Kind == "show" && parent != "" {
					c.dir = parent
				}
			}
			if !cleaned[c] {
				cleaned[c] = true
				cleans = append(cleans, c)
			}
		}
		if u.Change != Deleted {
			if inside {
				scans = append(scans, dir)
			} else {
				scanAll = true
			}
		}
	}
	for _, c := range cleans {
		if err := l.kodiWaitIdle(ctx, m); err != nil {
			return err
		}
		params := map[string]any{"showdialogs": false, "content": c.content}
		if c.dir != "" {
			params["directory"] = c.dir
		}
		if _, err := l.kodiCall(ctx, m, "VideoLibrary.Clean", params); err != nil {
			return err
		}
	}
	if len(scans) == 0 && !scanAll {
		return nil
	}
	if err := l.kodiWaitIdle(ctx, m); err != nil {
		return err
	}
	params := map[string]any{"showdialogs": false}
	if len(scans) == 1 && !scanAll {
		if parent := kodiParent(scans[0]); parent != "" {
			l.kodiRefreshListing(ctx, m, parent)
		}
		params["directory"] = scans[0]
	}
	_, err := l.kodiCall(ctx, m, "VideoLibrary.Scan", params)
	return err
}

// kodiIdleWait is how long kodiWaitIdle waits for Kodi to finish a library
// job, and kodiIdlePoll how often it asks.
var kodiIdleWait, kodiIdlePoll = 10 * time.Minute, 2 * time.Second

// errKodiBusy: Kodi kept scanning or cleaning its library the whole wait.
var errKodiBusy = errors.New("Kodi was still scanning or cleaning its library after 10 minutes, so HolyArrs did not ask again; the next change will")

// kodiWaitIdle waits until Kodi scans and cleans nothing. A Kodi that does not
// answer the question is not waited for.
func (l *Linker) kodiWaitIdle(ctx context.Context, m domain.MediaServer) error {
	deadline := time.Now().Add(kodiIdleWait)
	for {
		r, err := l.kodiCall(ctx, m, "XBMC.GetInfoBooleans", map[string]any{"booleans": []string{"Library.IsScanningVideo"}})
		if err != nil {
			return nil
		}
		var a map[string]bool
		if json.Unmarshal(r, &a) != nil || !a["Library.IsScanningVideo"] {
			return nil
		}
		if time.Now().After(deadline) {
			return errKodiBusy
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(kodiIdlePoll):
		}
	}
}

// kodiSources lists the folders of Kodi's video sources, each with its
// closing separator; a multipath source gives each of its folders. ok is
// false when Kodi did not answer the list, so the caller keeps to the
// folders it was given.
func (l *Linker) kodiSources(ctx context.Context, m domain.MediaServer) (dirs []string, ok bool) {
	r, err := l.kodiCall(ctx, m, "Files.GetSources", map[string]any{"media": "video"})
	if err != nil {
		return nil, false
	}
	var a struct {
		Sources []struct {
			File string `json:"file"`
		} `json:"sources"`
	}
	if json.Unmarshal(r, &a) != nil {
		return nil, false
	}
	for _, s := range a.Sources {
		if rest, isMulti := strings.CutPrefix(s.File, "multipath://"); isMulti {
			for _, part := range strings.Split(rest, "/") {
				if p, err := url.PathUnescape(part); err == nil && p != "" {
					dirs = append(dirs, kodiDir(p))
				}
			}
			continue
		}
		if s.File != "" {
			dirs = append(dirs, kodiDir(s.File))
		}
	}
	return dirs, true
}

// kodiInSources says whether dir sits in one of Kodi's source folders.
// SMB shares and Windows paths compare without case, as their servers do.
func kodiInSources(dir string, sources []string) bool {
	for _, s := range sources {
		d, p := dir, s
		if strings.HasPrefix(strings.ToLower(s), "smb://") || strings.Contains(s, `\`) {
			d, p = strings.ToLower(d), strings.ToLower(p)
		}
		if strings.HasPrefix(d, p) {
			return true
		}
	}
	return false
}

// kodiTest reads Kodi's name and version, which also checks the sign-in.
func (l *Linker) kodiTest(ctx context.Context, m domain.MediaServer) (string, error) {
	r, err := l.kodiCall(ctx, m, "Application.GetProperties", map[string]any{"properties": []string{"name", "version"}})
	if err != nil {
		return "", err
	}
	var p struct {
		Name    string `json:"name"`
		Version struct {
			Major int `json:"major"`
			Minor int `json:"minor"`
		} `json:"version"`
	}
	if json.Unmarshal(r, &p) != nil || p.Name == "" {
		return "", doctor.Mark(doctor.WrongApp, nil)
	}
	return fmt.Sprintf("%s %d.%d", p.Name, p.Version.Major, p.Version.Minor), nil
}

// ErrNoKodiUser asks for the user name and password of Kodi's web server.
var ErrNoKodiUser = errors.New("type the user name and password of Kodi's web server (Settings, Services, Control)")

// secretOf is what the vault keeps: the token, or for a Subsonic-style
// server or Kodi its user name and password.
func secretOf(kind string, in Input) (string, error) {
	if kind == "kodi" {
		s, err := subsonicSecret(in.Username, in.Token)
		if err != nil {
			return "", ErrNoKodiUser
		}
		return s, nil
	}
	if kind == "subsonic" {
		return subsonicSecret(in.Username, in.Token)
	}
	return strings.TrimSpace(in.Token), nil
}
