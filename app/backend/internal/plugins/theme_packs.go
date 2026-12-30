package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// Theme pack limits: a pack is colours plus a few pictures and short videos.
const (
	maxThemePack      = 4 << 20 // the .theme file as sent
	maxThemePlain     = 4 << 20 // every file unpacked, together
	maxThemeFiles     = 40
	maxThemeWebp      = 512 << 10
	maxThemeMP4       = 2 << 20
	maxThemeJSON      = 8 << 10
	maxThemeFont      = 256 << 10
	maxThemeBundle    = 50 << 20 // a .holytheme file, an offline bundle or a lone .theme brought by hand
	themeListName     = "themes.json"
	themeListCache    = "list.json" // the last themes.json that checked out
	themeStateFile    = "state.json"
	themeSourceRepo   = "repo"
	themeSourceBundle = "bundle"
	themeSourceHand   = "unsigned"
)

// themeAssetRe is every file name a pack may hold besides theme.json. The
// names are fixed and flat, so no path can leave the pack's folder.
var themeAssetRe = regexp.MustCompile(`^(assets/([a-z0-9][a-z0-9-]{0,31}/)?)?[a-z0-9][a-z0-9_-]{0,63}\.(webp|avif|png|mp4|webm|woff2|ogg)$`)

// themeAssetDirRe is a folder entry some zip tools add.
var themeAssetDirRe = regexp.MustCompile(`^assets/([a-z0-9][a-z0-9-]{0,31}/)?$`)

// currentThemeVersion in an asset address means the installed version.
const currentThemeVersion = "current"

// Theme pack refusals.
var (
	ErrThemePack     = errors.New("theme pack failed its check")
	ErrThemeUnsigned = errors.New("this theme file is not on the signed theme list")
	ErrThemeNoList   = errors.New("no theme list address is set")
)

// formerBuiltIns are the themes that move from the app into the theme
// repo. Until the app stops carrying them, a pack may still use their ids.
var formerBuiltIns = []string{"retro", "cyberpunk", "matrix", "glass", "christmas", "ocean"}

// ThemePacks downloads, checks and keeps the theme packs. A pack is data
// only (a theme file, pictures and videos); nothing in it is ever run.
type ThemePacks struct {
	// Dir holds one folder per pack and the state file.
	Dir string
	// ListURL is the https base themes.json and the packs are served from.
	ListURL string
	// PackExt is the pack file ending below ListURL; empty means ".theme".
	PackExt string
	// Keys are the pinned theme list keys, apart from the plugin keys.
	Keys []ed25519.PublicKey
	// Engine gives the HTTP client and the app version.
	Engine *Engine

	mu sync.Mutex
	st *themeState
	// prev holds packs fetched for a look before install, by id (a few).
	prev map[string]previewPack
	// prevOrder is prev's ids, oldest first.
	prevOrder []string
	busy      map[string]bool
	// last is the last list that checked out, kept for when the list
	// address can't be reached.
	last *List
	// statEng fetches and keeps stats.json from the theme list address.
	statEng *Engine
}

type themeState struct {
	ListCounter uint64                    `json:"list_counter"`
	Packs       map[string]themeInstalled `json:"packs"`
}

type themeInstalled struct {
	Version string   `json:"version"`
	SHA256  string   `json:"sha256"`
	Size    int64    `json:"size"`
	Source  string   `json:"source"`
	Assets  []string `json:"assets"`
}

// ThemePackRow is one pack as the API shows it.
type ThemePackRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Author and Description say who made a listed pack and what it is, before
	// it is installed; empty when not known. They come from stats.json.
	Author      string `json:"author,omitempty"`
	Description string `json:"description,omitempty"`
	// State is installed, available or needs_app.
	State     string `json:"state"`
	Version   string `json:"version,omitempty"`
	Installed string `json:"installed,omitempty"`
	Update    bool   `json:"update,omitempty"`
	Size      int64  `json:"size,omitempty"`
	NeedsApp  string `json:"needs_app,omitempty"`
	Source    string `json:"source,omitempty"`
	AssetBase string `json:"asset_base,omitempty"`
	// Downloads and Stats are the public numbers from the list's stats.json,
	// as plugins have them; the page shows New and Trending from them.
	Downloads *int64          `json:"downloads,omitempty"`
	Stats     *ThemePackStats `json:"stats,omitempty"`
}

// ThemePackStats is when a pack was first listed and its downloads this week.
type ThemePackStats struct {
	Listed string `json:"listed,omitempty"`
	Week   *int64 `json:"week,omitempty"`
}

// ThemePackList is the list and, when the list address could not be
// reached, why (installed packs are still listed).
type ThemePackList struct {
	Packs []ThemePackRow `json:"packs"`
	Error string         `json:"error,omitempty"`
	// Offline is HOLYARRS_OFFLINE=on: Refresh, installs and updates are off.
	Offline bool `json:"offline,omitempty"`
}

// AssetBase is where a pack's files are served.
func AssetBase(id, version string) string {
	return "/api/v1/public/theme-assets/" + id + "/" + version + "/"
}

// List fetches the signed theme list and shows it with the installed packs.
func (t *ThemePacks) List(ctx context.Context) ThemePackList {
	out := ThemePackList{Packs: []ThemePackRow{}, Offline: outbound.Offline()}
	list, err := t.fetchList(ctx)
	if err != nil {
		out.Error = shortReason(err)
	}
	stats := t.stats(list)
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.load()
	seen := map[string]bool{}
	if list != nil {
		for _, en := range newestEntries(list.Entries) {
			row := ThemePackRow{ID: en.ID, Name: en.Name, State: "available", Version: en.Version, Size: en.Size}
			if row.Name == "" {
				row.Name = en.ID
			}
			if t.tooOld(en.MinAppVersion) {
				row.State, row.NeedsApp = "needs_app", en.MinAppVersion
			}
			if p, ok := st.Packs[en.ID]; ok {
				row.State, row.Installed, row.Source = "installed", p.Version, p.Source
				row.Update = p.Version != en.Version && newerVersion(en.Version, p.Version) && !t.tooOld(en.MinAppVersion)
				row.AssetBase = AssetBase(en.ID, p.Version)
			}
			if s, ok := stats[en.ID]; ok {
				row.Downloads = s.Downloads
				// A file added by hand may be another theme with a listed id.
				if row.Source != themeSourceHand {
					row.Author, row.Description = accounts.ThemeCredit(s.Author, s.Description)
				}
				if s.Listed != "" || s.Week != nil {
					row.Stats = &ThemePackStats{Listed: s.Listed, Week: s.Week}
				}
			}
			seen[en.ID] = true
			out.Packs = append(out.Packs, row)
		}
	}
	ids := make([]string, 0, len(st.Packs))
	for id := range st.Packs {
		if !seen[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		p := st.Packs[id]
		name := id
		if th, ok := t.readTheme(id); ok {
			name = th.Name
		}
		out.Packs = append(out.Packs, ThemePackRow{ID: id, Name: name, State: "installed", Installed: p.Version, Source: p.Source, AssetBase: AssetBase(id, p.Version)})
	}
	return out
}

// Install fetches the newest listed pack for id, checks it and keeps it.
// It is also Update: an installed pack is swapped in one step.
func (t *ThemePacks) Install(ctx context.Context, id string) error {
	if !idRe.MatchString(id) {
		return fmt.Errorf("%w: %s", ErrNotListed, id)
	}
	if !t.claim(id) {
		return fmt.Errorf("%s is already being installed", id)
	}
	defer t.release(id)
	en, packed, err := t.fetchListed(ctx, t.fetcher(), id, func(en Entry) bool {
		t.mu.Lock()
		defer t.mu.Unlock()
		cur, had := t.load().Packs[id]
		return had && cur.Version == en.Version && cur.SHA256 == en.SHA256
	})
	if err != nil || packed == nil {
		return err
	}
	return t.keep(packed, id, en.Version, themeSourceRepo)
}

// fetchListed downloads the newest listed pack for id with from and checks it against
// the signed list's hash. When have says the listed entry is already held,
// nothing is downloaded and the pack is nil.
func (t *ThemePacks) fetchListed(ctx context.Context, from *Engine, id string, have func(Entry) bool) (Entry, []byte, error) {
	list, err := t.fetchList(ctx)
	if err != nil {
		return Entry{}, nil, err
	}
	var en Entry
	found := false
	for _, x := range newestEntries(list.Entries) {
		if x.ID == id {
			en, found = x, true
		}
	}
	if !found {
		return en, nil, fmt.Errorf("%w: %s", ErrNotListed, id)
	}
	if t.tooOld(en.MinAppVersion) {
		return en, nil, fmt.Errorf("%w: needs HolyArrs %s or newer", ErrNeedsNewerApp, en.MinAppVersion)
	}
	if have(en) {
		return en, nil, nil
	}
	rel := en.FileURL
	if rel == "" {
		ext := t.PackExt
		if ext == "" {
			ext = ".theme"
		}
		rel = "themes/" + id + "-" + en.Version + ext
	}
	body, err := from.fetchBody(ctx, rel, maxThemePack)
	if err != nil {
		return en, nil, err
	}
	packed, err := readCapped(body, maxThemePack)
	body.Close()
	if err != nil {
		return en, nil, err
	}
	if got := sha256Hex(packed); got != en.SHA256 {
		return en, nil, fmt.Errorf("%w: theme pack %s, list %s", ErrHashMismatch, got, en.SHA256)
	}
	return en, packed, nil
}

// Remove deletes an installed pack.
func (t *ThemePacks) Remove(id string) error {
	if !idRe.MatchString(id) {
		return fmt.Errorf("%w: %s", ErrNotInstalled, id)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.load()
	if _, ok := st.Packs[id]; !ok {
		return fmt.Errorf("%w: %s", ErrNotInstalled, id)
	}
	delete(st.Packs, id)
	if err := t.saveLocked(st); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(t.Dir, id))
}

// Import installs from a file brought by hand: an offline bundle (a zip
// with a signed themes.json and .theme files) or a lone .theme. A lone
// .theme the signed list does not name installs only when unsigned is
// true (an admin confirmed). It returns the ids installed.
func (t *ThemePacks) Import(ctx context.Context, data []byte, unsigned bool) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: not a zip file", ErrThemePack)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	if lf, ok := files[themeListName]; ok {
		return t.importBundle(lf, files)
	}
	if _, ok := files["theme.json"]; !ok {
		return nil, fmt.Errorf("%w: neither a theme pack nor a theme bundle", ErrThemePack)
	}
	th, _, err := checkThemePack(data, "")
	if err != nil {
		return nil, err
	}
	sum := sha256Hex(data)
	t.mu.Lock()
	last := t.last
	t.mu.Unlock()
	if last == nil {
		last, _ = t.fetchList(ctx)
	}
	if last != nil {
		for _, en := range last.Entries {
			if en.ID == th.ID && en.SHA256 == sum {
				return []string{th.ID}, t.keep(data, th.ID, en.Version, themeSourceRepo)
			}
		}
	}
	if !unsigned {
		return nil, ErrThemeUnsigned
	}
	v := th.Version
	if !semverRe.MatchString(v) {
		v = "0.0.0-imported." + sum[:12]
	}
	return []string{th.ID}, t.keep(data, th.ID, v, themeSourceHand)
}

// Themes are the installed packs for the theme list, each re-checked.
func (t *ThemePacks) Themes() []accounts.PackTheme {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	st := t.load()
	ids := make([]string, 0, len(st.Packs))
	for id := range st.Packs {
		ids = append(ids, id)
	}
	packs := maps.Clone(st.Packs)
	t.mu.Unlock()
	slices.Sort(ids)
	var out []accounts.PackTheme
	for _, id := range ids {
		th, ok := t.readTheme(id)
		if !ok {
			continue
		}
		p := packs[id]
		out = append(out, accounts.PackTheme{ID: id, Version: p.Version, Source: p.Source, AssetBase: AssetBase(id, p.Version), Assets: p.Assets, Theme: th})
	}
	return out
}

// Asset opens one of an installed pack's files for serving. Only exact
// names the pack holds, at the version installed, are found.
func (t *ThemePacks) Asset(id, version, rel string) (*os.File, error) {
	if !idRe.MatchString(id) || !themeAssetRe.MatchString(rel) {
		return nil, fs.ErrNotExist
	}
	t.mu.Lock()
	p, ok := t.load().Packs[id]
	t.mu.Unlock()
	if !ok || !slices.Contains(p.Assets, rel) {
		return nil, fs.ErrNotExist
	}
	// The pack's version, or the version its theme.json names (the web app
	// builds asset addresses from the theme file alone: theme-file.ts assetUrl).
	// A copy of the theme asks for whichever version is installed.
	if version != currentThemeVersion && p.Version != version {
		if th, ok := t.readTheme(id); !ok || th.Version != version {
			return nil, fs.ErrNotExist
		}
	}
	return os.Open(filepath.Join(t.Dir, id, filepath.FromSlash(rel)))
}

func (t *ThemePacks) importBundle(lf *zip.File, files map[string]*zip.File) ([]string, error) {
	raw, err := readZipFile(lf, maxListSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrThemePack, err)
	}
	e := t.Engine
	if e == nil || len(t.Keys) == 0 {
		return nil, ErrNoKey
	}
	// A bundle may be older than the list seen online; it is still signed.
	list, _, err := (&Engine{Keys: t.Keys}).verify(raw, KindThemes, 0)
	if err != nil {
		return nil, fmt.Errorf("theme list: %w", err)
	}
	var done []string
	for _, en := range newestEntries(list.Entries) {
		f, ok := files[en.ID+"-"+en.Version+".theme"]
		if !ok || t.tooOld(en.MinAppVersion) {
			continue
		}
		packed, err := readZipFile(f, maxThemePack)
		if err != nil {
			return done, fmt.Errorf("%w: %s: %v", ErrThemePack, en.ID, err)
		}
		if sha256Hex(packed) != en.SHA256 {
			return done, fmt.Errorf("%w: %s", ErrHashMismatch, en.ID)
		}
		if err := t.keep(packed, en.ID, en.Version, themeSourceBundle); err != nil {
			return done, err
		}
		done = append(done, en.ID)
	}
	if len(done) == 0 {
		return nil, fmt.Errorf("%w: the bundle has no pack this app can use", ErrThemePack)
	}
	return done, nil
}

// keep checks a pack and swaps it in: unpacked into <id>.new, then renamed
// over the old folder, so a failed install leaves the old pack in place.
func (t *ThemePacks) keep(packed []byte, id, version, source string) error {
	if !safeVersion(version) {
		return fmt.Errorf("%w: version %q", ErrThemePack, version)
	}
	if !idRe.MatchString(id) {
		return fmt.Errorf("%w: bad id %q", ErrThemePack, id)
	}
	_, files, err := checkThemePack(packed, id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.Dir, 0o700); err != nil {
		return fmt.Errorf("themes folder: %w", err)
	}
	dir := filepath.Join(t.Dir, id)
	tmp, old := dir+".new", dir+".old"
	os.RemoveAll(tmp)
	os.RemoveAll(old)
	var assets []string
	for name, b := range files {
		if name != "theme.json" && !themeAssetRe.MatchString(name) {
			os.RemoveAll(tmp)
			return fmt.Errorf("%w: bad file name %q", ErrThemePack, name)
		}
		p := filepath.Join(tmp, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		if name != "theme.json" {
			assets = append(assets, name)
		}
	}
	slices.Sort(assets)
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, err := os.Stat(dir); err == nil {
		if err := os.Rename(dir, old); err != nil {
			os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		os.Rename(old, dir)
		os.RemoveAll(tmp)
		return err
	}
	os.RemoveAll(old)
	st := t.load()
	st.Packs[id] = themeInstalled{Version: version, SHA256: sha256Hex(packed), Size: int64(len(packed)), Source: source, Assets: assets}
	return t.saveLocked(st)
}

// checkThemePack opens a .theme and checks every rule; it returns the
// cleaned theme and the files by name. wantID, when set, must be the id
// inside.
func checkThemePack(packed []byte, wantID string) (accounts.ThemeFile, map[string][]byte, error) {
	var none accounts.ThemeFile
	bad := func(format string, a ...any) (accounts.ThemeFile, map[string][]byte, error) {
		return none, nil, fmt.Errorf("%w: "+format, append([]any{ErrThemePack}, a...)...)
	}
	if len(packed) > maxThemePack {
		return bad("over %d bytes", maxThemePack)
	}
	zr, err := zip.NewReader(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		return bad("not a zip file")
	}
	files := map[string][]byte{}
	var total int64
	for _, f := range zr.File {
		if themeAssetDirRe.MatchString(f.Name) {
			continue // folder entries some zip tools add
		}
		if f.Mode()&fs.ModeType != 0 {
			return bad("%s is not a plain file", f.Name)
		}
		if f.Name != "theme.json" && !themeAssetRe.MatchString(f.Name) {
			return bad("%q is not a file a theme pack may hold", f.Name)
		}
		if _, dup := files[f.Name]; dup {
			return bad("%s is in the pack twice", f.Name)
		}
		if len(files) >= maxThemeFiles {
			return bad("more than %d files", maxThemeFiles)
		}
		limit := int64(maxThemeJSON)
		switch path.Ext(f.Name) {
		case ".webp":
			limit = maxThemeWebp
		case ".avif", ".png":
			limit = maxThemeWebp
		case ".mp4", ".webm", ".ogg":
			limit = maxThemeMP4
		case ".woff2":
			limit = maxThemeFont
		}
		b, err := readZipFile(f, limit)
		if err != nil {
			return bad("%s: %v", f.Name, err)
		}
		if total += int64(len(b)); total > maxThemePlain {
			return bad("unpacks to over %d bytes", maxThemePlain)
		}
		if !magicOK(f.Name, b) {
			return bad("%s is not the kind of file its name says", f.Name)
		}
		files[f.Name] = b
	}
	raw, ok := files["theme.json"]
	if !ok {
		return bad("no theme.json")
	}
	th, _, err := accounts.CheckTheme(raw)
	if err != nil {
		return bad("theme.json: %v", err)
	}
	if wantID != "" && th.ID != wantID {
		return bad("theme.json is %q, not %q", th.ID, wantID)
	}
	if !idRe.MatchString(th.ID) {
		return bad("bad id %q", th.ID)
	}
	if _, built := accounts.BuiltInTheme(th.ID); built && !slices.Contains(formerBuiltIns, th.ID) {
		return bad("%q is a built-in theme", th.ID)
	}
	return th, files, nil
}

// magicOK checks a file's first bytes match its extension.
func magicOK(name string, b []byte) bool {
	switch path.Ext(name) {
	case ".webp":
		return len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP"
	case ".mp4", ".avif":
		return len(b) >= 12 && string(b[4:8]) == "ftyp"
	case ".png":
		return len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n"
	case ".webm":
		return len(b) >= 4 && string(b[:4]) == "\x1a\x45\xdf\xa3"
	case ".woff2":
		return len(b) >= 4 && string(b[:4]) == "wOF2"
	case ".ogg":
		return len(b) >= 4 && string(b[:4]) == "OggS"
	}
	return true
}

func readZipFile(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("over %d bytes", limit)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return readCapped(rc, limit)
}

// readCapped reads r, refusing more than limit bytes.
func readCapped(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFetch, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%w: over %d bytes", ErrFileTooLarge, limit)
	}
	return b, nil
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// newestEntries keeps the newest version listed for each id, in list order.
func newestEntries(entries []Entry) []Entry {
	var out []Entry
	at := map[string]int{}
	for _, en := range entries {
		if i, ok := at[en.ID]; ok {
			if newerVersion(en.Version, out[i].Version) {
				out[i] = en
			}
			continue
		}
		at[en.ID] = len(out)
		out = append(out, en)
	}
	return out
}

// fetchList fetches and checks themes.json; the last good list is kept
// for when the address can't be reached.
func (t *ThemePacks) fetchList(ctx context.Context) (*List, error) {
	e := t.Engine
	if e == nil || len(t.Keys) == 0 {
		return nil, ErrNoKey
	}
	if t.ListURL == "" {
		return nil, ErrThemeNoList
	}
	t.mu.Lock()
	lastCounter := t.load().ListCounter
	cached := t.last
	t.mu.Unlock()
	raw, err := t.fetcher().fetch(ctx, themeListName)
	if err == nil {
		var list *List
		if list, _, err = (&Engine{Keys: t.Keys}).verify(raw, KindThemes, lastCounter); err == nil {
			t.mu.Lock()
			t.last = list
			if t.Dir != "" {
				if werr := writeFileSynced(filepath.Join(t.Dir, themeListCache), raw); werr != nil {
					log.Printf("themes: %v", werr)
				}
			}
			st := t.load()
			if list.Counter > st.ListCounter {
				st.ListCounter = list.Counter
				if serr := t.saveLocked(st); serr != nil {
					log.Printf("themes: %v", serr)
				}
			}
			t.mu.Unlock()
			return list, nil
		}
		err = fmt.Errorf("theme list: %w", err)
	}
	if cached == nil && t.Dir != "" && errors.Is(err, ErrFetch) {
		// After a restart, when the list address can't be reached (offline
		// mode, for example), use the last list kept on disk.
		if saved, rerr := os.ReadFile(filepath.Join(t.Dir, themeListCache)); rerr == nil {
			if list, _, verr := (&Engine{Keys: t.Keys}).verify(saved, KindThemes, 0); verr == nil {
				t.mu.Lock()
				if t.last == nil {
					t.last = list
				}
				cached = t.last
				t.mu.Unlock()
			}
		}
	}
	if cached != nil {
		log.Printf("themes: using the last theme list: %v", err)
		return cached, nil
	}
	return nil, err
}

// fetcher is the engine's client pointed at the theme list address.
// stats gives the theme list's public numbers, fetched like the plugin
// list's; none when the list itself could not be read.
func (t *ThemePacks) stats(list *List) map[string]Stat {
	if list == nil || t.Engine == nil || t.ListURL == "" {
		return nil
	}
	t.mu.Lock()
	if t.statEng == nil {
		t.statEng = t.fetcher()
	}
	e := t.statEng
	t.mu.Unlock()
	return e.stats()
}

func (t *ThemePacks) fetcher() *Engine {
	return &Engine{ListURL: t.ListURL, HTTP: t.Engine.HTTP}
}

func (t *ThemePacks) tooOld(min string) bool {
	return min != "" && t.Engine != nil && t.Engine.tooOld(min)
}

func (t *ThemePacks) claim(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.load()
	if t.busy[id] {
		return false
	}
	t.busy[id] = true
	return true
}

func (t *ThemePacks) release(id string) {
	t.mu.Lock()
	delete(t.busy, id)
	t.mu.Unlock()
}

// readTheme reads and re-checks an installed pack's theme file.
func (t *ThemePacks) readTheme(id string) (accounts.ThemeFile, bool) {
	b, err := os.ReadFile(filepath.Join(t.Dir, id, "theme.json"))
	if err != nil {
		return accounts.ThemeFile{}, false
	}
	th, _, err := accounts.CheckTheme(b)
	return th, err == nil && th.ID == id
}

// load reads the state once; the caller holds mu.
func (t *ThemePacks) load() *themeState {
	if t.st != nil {
		return t.st
	}
	t.busy = map[string]bool{}
	st := &themeState{}
	raw, err := os.ReadFile(filepath.Join(t.Dir, themeStateFile))
	if err == nil && json.Unmarshal(raw, st) != nil {
		log.Printf("themes: %s was damaged; starting with no packs", themeStateFile)
		st = &themeState{}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("themes: reading %s: %v", themeStateFile, err)
	}
	if st.Packs == nil {
		st.Packs = map[string]themeInstalled{}
	}
	for id := range st.Packs {
		if !idRe.MatchString(id) || strings.ContainsAny(id, `/\.`) {
			delete(st.Packs, id)
		}
	}
	t.st = st
	return st
}

func (t *ThemePacks) saveLocked(st *themeState) error {
	if err := os.MkdirAll(t.Dir, 0o700); err != nil {
		return fmt.Errorf("themes folder: %w", err)
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeFileSynced(filepath.Join(t.Dir, themeStateFile), b)
}
