package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// ownThemesMax is how many themes one person may keep.
const ownThemesMax = 50

// settingDefaultTheme (this_app group) is the pick new people and the sign-in page get.
const settingDefaultTheme = "theme_default"

// settingCustomCSS (this_app group) is the admin's extra stylesheet; empty means off.
const settingCustomCSS = "theme_custom_css"

// customCSSMax keeps the stylesheet small enough to send on every page load.
const customCSSMax = 64 << 10

var accentRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// ThemePick is what a person picked: a built-in theme by id, one of
// their own themes (Mine) or a theme a plugin brings (Plugin and ID),
// shown light, dark or following the system.
type ThemePick struct {
	ID          string `json:"id"`
	Mine        int64  `json:"mine,omitempty"`
	Plugin      string `json:"plugin,omitempty"`
	Mode        string `json:"mode"`
	Accent      string `json:"accent"`
	ColourBlind bool   `json:"colour_blind"`
}

type myThemeView struct {
	Pick    ThemePick  `json:"pick"`
	Default ThemePick  `json:"default"`
	Saved   bool       `json:"saved"`
	Theme   *ThemeFile `json:"theme,omitempty"`
}

// Themes: everyone, Kids included, picks their own look and keeps their own
// themes; only the owner or an admin sets the server default.
func (a *Auth) themeRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/my/theme", a.getMyTheme)
	m.HandleFunc("PUT /api/v1/my/theme", a.putMyTheme)
	m.HandleFunc("GET /api/v1/my/themes", a.listMyThemes)
	m.HandleFunc("POST /api/v1/my/themes", a.addMyTheme)
	m.HandleFunc("PUT /api/v1/my/themes/{id}", a.changeMyTheme)
	m.HandleFunc("DELETE /api/v1/my/themes/{id}", a.deleteMyTheme)
	m.HandleFunc("GET /api/v1/settings/theme", a.getDefaultTheme)
	m.HandleFunc("PUT /api/v1/settings/theme", a.putDefaultTheme)
	m.HandleFunc("GET /api/v1/settings/theme/css", a.getCustomCSS)
	m.HandleFunc("PUT /api/v1/settings/theme/css", a.putCustomCSS)
	// Admin custom CSS as its own stylesheet, so it never mixes with theme files.
	m.HandleFunc("GET /api/v1/public/custom.css", a.serveCustomCSS)
}

func (a *Auth) getMyTheme(w http.ResponseWriter, r *http.Request) {
	me, _ := webserver.From(r.Context())
	v := myThemeView{Default: a.defaultTheme(r)}
	s, err := themePickJSON(r.Context(), a.s.Read(), me.UserID)
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	v.Pick = v.Default
	if s != "" && json.Unmarshal([]byte(s), &v.Pick) == nil {
		v.Saved = true
	}
	if t, ok := a.packTheme(v.Pick.ID); ok && v.Pick.Plugin == "" && v.Pick.Mine <= 0 {
		if _, built := BuiltInTheme(v.Pick.ID); !built {
			v.Theme = &t.Theme
		}
	} else if _, ok := BuiltInTheme(v.Pick.ID); !ok && v.Pick.Plugin == "" && v.Pick.Mine <= 0 {
		// A built-in that was removed (neon, holiday, paper): the server default takes over,
		// keeping the person's light/dark choice and colour-blind setting.
		mode, cb := v.Pick.Mode, v.Pick.ColourBlind
		v.Pick = v.Default
		v.Pick.Mode, v.Pick.ColourBlind = mode, cb
	}
	if v.Pick.Plugin != "" {
		if t, ok := a.pluginTheme(v.Pick.Plugin, v.Pick.ID); ok {
			v.Theme = &t
		} else {
			// The plugin was stopped or removed: the server default takes over.
			v.Pick = v.Default
		}
	}
	if v.Pick.Mine > 0 {
		js, err := ownThemeJSON(r.Context(), a.s.Read(), me.UserID, v.Pick.Mine)
		var t ThemeFile
		if err == nil && json.Unmarshal([]byte(js), &t) == nil {
			v.Theme = &t
		} else {
			// The theme was deleted: show the default rather than a stale id.
			v.Pick = v.Default
		}
	}
	writeJSON(w, http.StatusOK, v)
}

func (a *Auth) putMyTheme(w http.ResponseWriter, r *http.Request) {
	var p ThemePick
	if !webserver.Decode(w, r, &p, `send {"id": "holyarrs", "mode": "system", "accent": "", "colour_blind": false}`) {
		return
	}
	me, _ := webserver.From(r.Context())
	if msg := a.checkPick(r, &p, me.UserID); msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	b, _ := json.Marshal(p)
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		return putThemePick(r.Context(), tx, me.UserID, string(b))
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	a.getMyTheme(w, r)
}

func (a *Auth) listMyThemes(w http.ResponseWriter, r *http.Request) {
	me, _ := webserver.From(r.Context())
	list, err := ownThemes(r.Context(), a.s.Read(), me.UserID)
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	for i := range list {
		_ = json.Unmarshal([]byte(list[i].raw), &list[i].Theme)
	}
	packs := a.packThemes()
	if packs == nil {
		packs = []PackTheme{}
	}
	plugins := a.pluginThemes()
	if plugins == nil {
		plugins = []PluginTheme{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"themes": list, "max": ownThemesMax, "plugins": plugins, "packs": packs})
}

func (a *Auth) addMyTheme(w http.ResponseWriter, r *http.Request) {
	t, nudged, ok := readTheme(w, r)
	if !ok {
		return
	}
	me, _ := webserver.From(r.Context())
	b, _ := json.Marshal(t)
	var id int64
	full := false
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		n, err := countOwnThemes(r.Context(), tx, me.UserID)
		if err != nil || n >= ownThemesMax {
			full = err == nil
			return err
		}
		id, err = addOwnTheme(r.Context(), tx, me.UserID, t.Name, string(b), a.now())
		return err
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	if full {
		fail(w, http.StatusConflict, "You can keep up to "+strconv.Itoa(ownThemesMax)+" themes. Delete one to add another.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "theme": t, "nudged": nudgedOrEmpty(nudged)})
}

func (a *Auth) changeMyTheme(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "bad theme id")
		return
	}
	t, nudged, ok := readTheme(w, r)
	if !ok {
		return
	}
	me, _ := webserver.From(r.Context())
	b, _ := json.Marshal(t)
	var found bool
	err = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		var err error
		found, err = changeOwnTheme(r.Context(), tx, me.UserID, id, t.Name, string(b), a.now())
		return err
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	if !found {
		fail(w, http.StatusNotFound, "no such theme")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "theme": t, "nudged": nudgedOrEmpty(nudged)})
}

func (a *Auth) deleteMyTheme(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "bad theme id")
		return
	}
	me, _ := webserver.From(r.Context())
	var found bool
	err = a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		var err error
		found, err = removeOwnTheme(r.Context(), tx, me.UserID, id)
		return err
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	if !found {
		fail(w, http.StatusNotFound, "no such theme")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) getDefaultTheme(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.defaultTheme(r))
}

// putDefaultTheme sets the server default: built-in themes only, so it
// never points at one person's own theme.
func (a *Auth) putDefaultTheme(w http.ResponseWriter, r *http.Request) {
	var p ThemePick
	if !webserver.Decode(w, r, &p, `send {"id": "holyarrs", "mode": "system", "accent": "", "colour_blind": false}`) {
		return
	}
	if msg := a.checkPick(r, &p, 0); msg != "" {
		fail(w, http.StatusBadRequest, msg)
		return
	}
	me, _ := webserver.From(r.Context())
	b, _ := json.Marshal(p)
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		return database.PutSetting(tx, settingsGroup, settingDefaultTheme, string(b), domain.Actor{Kind: "user", ID: me.UserID}, a.now())
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *Auth) getCustomCSS(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"css": a.customCSS(r.Context())})
}

// putCustomCSS keeps the admin's stylesheet; an empty one turns it off.
func (a *Auth) putCustomCSS(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CSS string `json:"css"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, customCSSMax+1024)
	if !webserver.Decode(w, r, &in, `send {"css": "body { ... }"}`) {
		return
	}
	css := strings.TrimSpace(in.CSS)
	if len(css) > customCSSMax {
		fail(w, http.StatusRequestEntityTooLarge, "Custom CSS can be up to 64 KB.")
		return
	}
	// A closing style tag would end the stylesheet early where a page inlines it; it is never needed in CSS.
	if strings.Contains(strings.ToLower(css), "</style") {
		fail(w, http.StatusBadRequest, "Custom CSS can't contain </style>.")
		return
	}
	me, _ := webserver.From(r.Context())
	err := a.s.WriteCore(r.Context(), func(tx *sql.Tx) error {
		return database.PutSetting(tx, settingsGroup, settingCustomCSS, css, domain.Actor{Kind: "user", ID: me.UserID}, a.now())
	})
	if err != nil {
		webserver.Internal(w, "accounts", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"css": css})
}

// serveCustomCSS sends the stylesheet as CSS only; with none set there is nothing to send.
// Safe mode sends none, so styles that hide the app can be switched off again.
func (a *Auth) serveCustomCSS(w http.ResponseWriter, r *http.Request) {
	css := a.customCSS(r.Context())
	if css == "" || a.safeMode {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(w, css)
}

func (a *Auth) customCSS(ctx context.Context) string {
	return database.SettingOr(ctx, a.s.Read(), settingsGroup, settingCustomCSS, "")
}

// defaultTheme is the server default pick: HolyArrs following the system unless an admin chose another.
func (a *Auth) defaultTheme(r *http.Request) ThemePick {
	p := ThemePick{ID: "holyarrs", Mode: "system"}
	if s := database.SettingOr(r.Context(), a.s.Read(), settingsGroup, settingDefaultTheme, ""); s != "" {
		var q ThemePick
		if json.Unmarshal([]byte(s), &q) == nil && a.checkPick(r, &q, 0) == "" {
			p = q
		}
	}
	return p
}

// checkPick cleans a pick and says what is wrong in plain words. userID 0
// allows built-in themes only.
func (a *Auth) checkPick(r *http.Request, p *ThemePick, userID int64) string {
	switch p.Mode {
	case "":
		p.Mode = "system"
	case "light", "dark", "system":
	default:
		return "pick light, dark or system"
	}
	if p.Accent != "" && !accentRe.MatchString(p.Accent) {
		return "pick an accent colour like #e5352b, or leave it empty"
	}
	if p.Plugin != "" {
		if userID == 0 {
			return "pick one of the built-in themes"
		}
		if _, ok := a.pluginTheme(p.Plugin, p.ID); !ok {
			return "no such theme"
		}
		p.Mine = 0
		return ""
	}
	if p.Mine > 0 {
		if userID == 0 {
			return "pick one of the built-in themes"
		}
		js, err := ownThemeJSON(r.Context(), a.s.Read(), userID, p.Mine)
		var t ThemeFile
		if err != nil || json.Unmarshal([]byte(js), &t) != nil {
			return "no such theme"
		}
		p.ID = t.ID
		return ""
	}
	if _, ok := BuiltInTheme(p.ID); !ok {
		if _, ok := a.packTheme(p.ID); !ok {
			return "pick one of the built-in themes"
		}
	}
	return ""
}

// readTheme reads and checks a theme file sent as the request body.
func readTheme(w http.ResponseWriter, r *http.Request) (ThemeFile, []ThemeNudge, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(themeRules.MaxBytes)))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "A theme file can be up to 8 KB.")
		return ThemeFile{}, nil, false
	}
	t, nudged, err := CheckTheme(b)
	switch {
	case err == errThemeTooBig:
		fail(w, http.StatusRequestEntityTooLarge, "A theme file can be up to 8 KB.")
		return ThemeFile{}, nil, false
	case err != nil:
		fail(w, http.StatusBadRequest, "This is not a theme file HolyArrs can read ("+err.Error()+").")
		return ThemeFile{}, nil, false
	}
	return t, nudged, true
}

func nudgedOrEmpty(n []ThemeNudge) []ThemeNudge {
	if n == nil {
		return []ThemeNudge{}
	}
	return n
}

// PluginTheme is a theme an installed plugin that is on brings; read-only,
// listed with the plugin's name.
type PluginTheme struct {
	Plugin     string    `json:"plugin"`
	PluginName string    `json:"plugin_name"`
	Theme      ThemeFile `json:"theme"`
}

// SetPluginThemes hands Auth the plugin engine's theme list; set once at start.
func (a *Auth) SetPluginThemes(f func() []PluginTheme) { a.pluginThemeList.Store(&f) }

// pluginThemes skips a plugin theme whose id an installed theme pack has:
// the pack wins.
func (a *Auth) pluginThemes() []PluginTheme {
	f := a.pluginThemeList.Load()
	if f == nil || *f == nil {
		return nil
	}
	all := (*f)()
	packs := a.packThemes()
	if len(packs) == 0 {
		return all
	}
	out := all[:0:0]
	for _, t := range all {
		if _, clash := a.packTheme(t.Theme.ID); clash {
			log.Printf("themes: plugin %s brings theme %q, which an installed theme pack already has; the pack is used", t.Plugin, t.Theme.ID)
			continue
		}
		out = append(out, t)
	}
	return out
}

// PackTheme is an installed theme pack: its theme and where its pictures
// and videos are served (AssetBase ends in a slash).
type PackTheme struct {
	ID        string    `json:"id"`
	Version   string    `json:"version"`
	Source    string    `json:"source"`
	AssetBase string    `json:"asset_base"`
	Assets    []string  `json:"assets"`
	Theme     ThemeFile `json:"theme"`
}

// SetThemePacks hands Auth the installed theme packs; set once at start.
func (a *Auth) SetThemePacks(f func() []PackTheme) { a.packThemeList.Store(&f) }

func (a *Auth) packThemes() []PackTheme {
	if f := a.packThemeList.Load(); f != nil && *f != nil {
		return (*f)()
	}
	return nil
}

func (a *Auth) packTheme(id string) (PackTheme, bool) {
	for _, t := range a.packThemes() {
		if t.ID == id {
			return t, true
		}
	}
	return PackTheme{}, false
}

// pluginTheme finds one plugin theme; false once its plugin is off or gone.
func (a *Auth) pluginTheme(plugin, id string) (ThemeFile, bool) {
	for _, t := range a.pluginThemes() {
		if t.Plugin == plugin && t.Theme.ID == id {
			return t.Theme, true
		}
	}
	return ThemeFile{}, false
}
