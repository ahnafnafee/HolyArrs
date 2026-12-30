package plugins

import (
	"context"
	"fmt"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// previewPack is a listed pack fetched and checked for a look, not installed.
type previewPack struct {
	sha256, themeVersion string
	theme                accounts.PackTheme
	files                map[string][]byte
}

// previewAgent names a look at a theme. The theme address counts a download
// for Go's own User-Agent only, so a look is not counted as an install.
const previewAgent = "HolyArrs-Preview"

// maxPreviews is above the number of packs listed; each holds at most 4 MB.
const maxPreviews = 16

// Preview fetches a listed pack and checks it the way Install does, without
// installing it. Its files are served from memory at the same addresses an
// installed pack uses, until it is installed or pushed out by newer looks.
func (t *ThemePacks) Preview(ctx context.Context, id string) (accounts.PackTheme, error) {
	var none accounts.PackTheme
	if !idRe.MatchString(id) {
		return none, fmt.Errorf("%w: %s", ErrNotListed, id)
	}
	for _, p := range t.Themes() {
		if p.ID == id {
			return p, nil
		}
	}
	var held previewPack
	from := t.fetcher()
	from.agent = previewAgent
	en, packed, err := t.fetchListed(ctx, from, id, func(en Entry) bool {
		t.mu.Lock()
		defer t.mu.Unlock()
		p, ok := t.prev[id]
		held = p
		return ok && p.theme.Version == en.Version && p.sha256 == en.SHA256
	})
	if err != nil {
		return none, err
	}
	if packed == nil {
		return held.theme, nil
	}
	th, files, err := checkThemePack(packed, id)
	if err != nil {
		return none, err
	}
	assets := []string{}
	kept := map[string][]byte{}
	for name, b := range files {
		if name != "theme.json" {
			assets = append(assets, name)
			kept[name] = b
		}
	}
	slices.Sort(assets)
	t.mu.Lock()
	if t.prev == nil {
		t.prev = map[string]previewPack{}
	}
	t.prevOrder = append(slices.DeleteFunc(t.prevOrder, func(k string) bool { return k == id }), id)
	if len(t.prevOrder) > maxPreviews {
		delete(t.prev, t.prevOrder[0])
		t.prevOrder = t.prevOrder[1:]
	}
	out := accounts.PackTheme{ID: id, Version: en.Version, Source: themeSourceRepo, AssetBase: AssetBase(id, en.Version), Assets: assets, Theme: th}
	t.prev[id] = previewPack{sha256: en.SHA256, themeVersion: th.Version, theme: out, files: kept}
	t.mu.Unlock()
	return out, nil
}

// previewAsset is one file of a pack fetched by Preview.
func (t *ThemePacks) previewAsset(id, version, rel string) ([]byte, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p, ok := t.prev[id]
	if !ok {
		return nil, false
	}
	b, ok := p.files[rel]
	return b, ok && (p.theme.Version == version || p.themeVersion == version)
}
