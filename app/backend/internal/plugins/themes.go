package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// Plugin themes: a manifest's "themes" names up to maxThemes theme files
// next to the manifest. Each is checked like an imported theme
// (accounts.CheckTheme) when the plugin installs; a bad path or file is
// skipped with a plain warning and never stops the install. The good ones
// are kept in .themes/<id>.json and shown while the plugin is on.

// maxThemes is how many theme files one plugin may bring.
const maxThemes = 10

// themePathRe is the only shape of a theme path: a plain file in themes/.
var themePathRe = regexp.MustCompile(`^themes/[a-z0-9][a-z0-9_-]{0,63}\.json$`)

// savedThemeSet is .themes/<id>.json.
type savedThemeSet struct {
	Themes   []accounts.ThemeFile `json:"themes"`
	Warnings []string             `json:"warnings,omitempty"`
}

// saveThemes reads, checks and keeps the theme files m lists; read gets one
// by its path. A plugin without themes keeps no file.
func (e *Engine) saveThemes(ctx context.Context, id string, m *Manifest, read func(rel string) ([]byte, error)) {
	if !idRe.MatchString(id) {
		return
	}
	path := filepath.Join(e.Dir, themesDir, id+".json")
	set := checkThemes(ctx, m.Themes, read)
	if len(set.Themes) == 0 && len(set.Warnings) == 0 {
		os.Remove(path)
		return
	}
	b, err := json.Marshal(set)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		_ = writeFileSynced(path, b)
	}
}

// checkThemes checks each listed theme file; a theme may not take a
// built-in's id or one used before it in the same plugin.
func checkThemes(ctx context.Context, list []string, read func(rel string) ([]byte, error)) savedThemeSet {
	var set savedThemeSet
	if len(list) > maxThemes {
		set.Warnings = append(set.Warnings, fmt.Sprintf("Only the first %d theme files are used; %d were listed.", maxThemes, len(list)))
		list = list[:maxThemes]
	}
	var ids []string
	for _, rel := range list {
		if ctx.Err() != nil {
			set.Warnings = append(set.Warnings, "Theme files were not all read in time; install again to retry.")
			break
		}
		if !themePathRe.MatchString(rel) {
			set.Warnings = append(set.Warnings, fmt.Sprintf("Skipped theme %q: theme files must be named like themes/my-theme.json.", clip(rel)))
			continue
		}
		b, err := read(rel)
		if err != nil {
			set.Warnings = append(set.Warnings, fmt.Sprintf("Skipped theme %s: it could not be read.", rel))
			continue
		}
		t, _, err := accounts.CheckTheme(b)
		if err != nil {
			set.Warnings = append(set.Warnings, fmt.Sprintf("Skipped theme %s: it is not a valid theme file (%v).", rel, err))
			continue
		}
		if _, builtIn := accounts.BuiltInTheme(t.ID); builtIn || slices.Contains(ids, t.ID) {
			set.Warnings = append(set.Warnings, fmt.Sprintf("Skipped theme %s: its id %q is already taken.", rel, t.ID))
			continue
		}
		ids = append(ids, t.ID)
		set.Themes = append(set.Themes, t)
	}
	return set
}

// clip keeps a manifest value short enough for a warning line.
func clip(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// savedThemes is what saveThemes kept for id; empty when nothing was kept.
func (e *Engine) savedThemes(id string) savedThemeSet {
	var set savedThemeSet
	if !idRe.MatchString(id) {
		return set
	}
	if b, err := os.ReadFile(filepath.Join(e.Dir, themesDir, id+".json")); err == nil {
		_ = json.Unmarshal(b, &set)
	}
	return set
}

// readDevFile reads rel (already checked by themePathRe) from a developer
// plugin's folder; a link is refused like the folder's other files.
func readDevFile(dir, rel string) ([]byte, error) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	for _, q := range []string{filepath.Dir(p), p} {
		if fi, err := os.Lstat(q); err != nil || fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s is missing or a link", rel)
		}
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Size() > maxListSize {
		return nil, fmt.Errorf("%s is missing or too large", rel)
	}
	return os.ReadFile(p)
}

// Themes are the themes of every installed plugin that is on, with the
// plugin's name; a stopped or removed plugin's themes are gone.
func (e *Engine) Themes() []accounts.PluginTheme {
	if e == nil || e.init() != nil {
		return nil
	}
	st, err := e.store.Load()
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(st.Plugins))
	for id, in := range st.Plugins {
		if in.Enabled {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var out []accounts.PluginTheme
	for _, id := range ids {
		set := e.savedThemes(id)
		if len(set.Themes) == 0 {
			continue
		}
		name := id
		if m := e.readManifest(id); m != nil && m.Name != "" {
			name = m.Name
		}
		for _, t := range set.Themes {
			out = append(out, accounts.PluginTheme{Plugin: id, PluginName: name, Theme: t})
		}
	}
	return out
}

// themesDir keeps each installed plugin's checked themes.
const themesDir = ".themes"

// dropSaved forgets a removed plugin's saved manifest and themes.
func (e *Engine) dropSaved(id string) {
	os.Remove(filepath.Join(e.Dir, manifestDir, id+".json"))
	os.Remove(filepath.Join(e.Dir, themesDir, id+".json"))
}
