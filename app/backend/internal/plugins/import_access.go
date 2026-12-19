package plugins

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// ChecksImports says id is turned on and granted sources.import-check, so
// it is expected to answer even while it restarts.
func (e *Engine) ChecksImports(id string) bool {
	if e.init() != nil {
		return true
	}
	st, err := e.store.Load()
	if err != nil {
		return true
	}
	p, ok := st.Plugins[id]
	return ok && p.Enabled && slices.Contains(e.GrantedScopes(id), "sources.import-check")
}

// ImportCheckHolders are the installed import-check plugins whose owner chose
// to hold a download in Review when they cannot answer. One that is stopped,
// failed or waiting for a new approval still counts: that is when it holds.
func (e *Engine) ImportCheckHolders() []string {
	if e.init() != nil {
		return nil
	}
	st, err := e.store.Load()
	if err != nil {
		return nil
	}
	var out []string
	for id, p := range st.Plugins {
		if p.Approval == nil || !p.Approval.ImportCheckHold || p.DisabledReason == keptReason {
			continue
		}
		// An unreadable manifest holds too: the owner asked for the check.
		m := e.readManifest(id)
		if m == nil || slices.Contains(m.Access.Actions, "sources.import-check") || slices.Contains(p.Approval.Kept, "sources.import-check") {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// ReplaceDir is the real folder a plugin handed back to be imported: a
// folder inside one of its read and write folders, for a plugin granted
// sources.import-replace.
func (e *Engine) ReplaceDir(id, folder, rel string) (string, error) {
	if !accounts.PluginScopesCover(e.GrantedScopes(id), "sources.import-replace") {
		return "", errors.New("the plugin may not replace downloaded files")
	}
	p, err := e.installed(id)
	if err != nil {
		return "", err
	}
	m := e.readManifest(id)
	return replaceDirIn(grantsFor(m, approvalFor(p, m)), folder, rel)
}

// replaceDirIn is the folder rel inside the read and write grant named
// folder, links followed. It is never the grant itself or outside it.
func replaceDirIn(grants []GrantedFolder, folder, rel string) (string, error) {
	sub := filepath.Clean(filepath.FromSlash(rel))
	if sub == "." || !filepath.IsLocal(sub) {
		return "", fmt.Errorf("%q is not a folder inside the plugin's folder", rel)
	}
	for _, g := range grants {
		if g.Name != folder || g.Mode != FolderReadWrite {
			continue
		}
		root, err := filepath.EvalSymlinks(g.Path)
		if err != nil {
			return "", err
		}
		dir, err := filepath.EvalSymlinks(filepath.Join(root, sub))
		if err != nil {
			return "", err
		}
		if r, err := filepath.Rel(root, dir); err != nil || r == "." || !filepath.IsLocal(r) {
			return "", fmt.Errorf("%q leads out of the plugin's folder", rel)
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return "", fmt.Errorf("%q is not a folder", rel)
		}
		return dir, nil
	}
	return "", fmt.Errorf("the plugin has no read and write folder named %q", folder)
}
