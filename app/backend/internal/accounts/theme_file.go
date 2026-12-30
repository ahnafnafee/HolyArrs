package accounts

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// themes/ holds schema.json and the built-in themes. The web app keeps the
// same files in lib/accounts/themes; a test checks the copies agree.
//
//go:embed themes/*.json
var themeFiles embed.FS

// themeSchema is themes/schema.json: string lists are choices (first is
// the default), number lists are min, max and default.
type themeSchema struct {
	MaxBytes    int      `json:"maxBytes"`
	IDPattern   string   `json:"idPattern"`
	NameMax     int      `json:"nameMax"`
	AuthorMax   int      `json:"authorMax"`
	VersionMax  int      `json:"versionMax"`
	Palette     []string `json:"palette"`
	MustRead    []string `json:"mustRead"`
	ReadOn      []string `json:"readOn"`
	MinContrast float64  `json:"minContrast"`
	Type        struct {
		Display   []string  `json:"display"`
		UI        []string  `json:"ui"`
		Weight    []float64 `json:"weight"`
		Uppercase bool      `json:"uppercase"`
		Tracking  []float64 `json:"tracking"`
	} `json:"type"`
	Shape struct {
		Radius   []float64 `json:"radius"`
		Border   []float64 `json:"border"`
		Shadow   []string  `json:"shadow"`
		Controls []string  `json:"controls"`
	} `json:"shape"`
	Effects struct {
		Glass     bool      `json:"glass"`
		Glow      bool      `json:"glow"`
		Pattern   []string  `json:"pattern"`
		Motion    []string  `json:"motion"`
		Particles []string  `json:"particles"`
		Amount    []float64 `json:"amount"`
		Logo      []string  `json:"logo"`
		Size      []float64 `json:"size"`
		Speed     []float64 `json:"speed"`
		Tint      []string  `json:"tint"`
	} `json:"effects"`
	// Sections are the optional engine blocks (surface, decor, backdrop...),
	// each described the same way: a string list is a choice, a number list
	// min/max/default, a bool a switch, and a string a kind of value
	// ("colour", "asset:image", "dir", "text:40"). A nested object is a
	// nested block.
	Sections map[string]map[string]any `json:"sections"`
	// Overridable are the sections light and dark may each change.
	Overridable []string `json:"overridable"`
	// Assets are the file kinds a theme may name, by extension.
	Assets map[string][]string `json:"assets"`
}

// ThemeFile is a checked theme: data only, no CSS, code or addresses.
type ThemeFile struct {
	Format  int    `json:"format"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Author  string `json:"author"`
	Version string `json:"version"`
	// From is the theme pack a copy takes its pictures and videos from.
	From string `json:"from,omitempty"`
	// Description is the About text; Contact an https link or an email;
	// GitHub the maker's GitHub name, which their name links to.
	Description string            `json:"description,omitempty"`
	Contact     string            `json:"contact,omitempty"`
	GitHub      string            `json:"github,omitempty"`
	Light       map[string]string `json:"light,omitempty"`
	Dark        map[string]string `json:"dark,omitempty"`
	Type        themeType         `json:"type"`
	Shape       themeShape        `json:"shape"`
	Effects     themeEffects      `json:"effects"`
	// The optional engine blocks (schema.json "sections"). Each keeps only
	// the keys the theme set, cleaned; the app fills the rest from the
	// schema defaults when it paints.
	DisplayFont map[string]any `json:"displayFont,omitempty"`
	Edge        map[string]any `json:"edge,omitempty"`
	Surface     map[string]any `json:"surface,omitempty"`
	Decor       map[string]any `json:"decor,omitempty"`
	Particles   map[string]any `json:"particles,omitempty"`
	Backdrop    map[string]any `json:"backdrop,omitempty"`
	Sound       map[string]any `json:"sound,omitempty"`
	// Overrides are per-mode changes to the overridable sections.
	Overrides map[string]any `json:"overrides,omitempty"`
}

type themeType struct {
	Display   string  `json:"display"`
	UI        string  `json:"ui"`
	Weight    float64 `json:"weight"`
	Uppercase bool    `json:"uppercase"`
	Tracking  float64 `json:"tracking"`
}

type themeShape struct {
	Radius float64 `json:"radius"`
	Border float64 `json:"border"`
	Shadow string  `json:"shadow"`
	// Controls is how buttons, toggles, tabs and fields are drawn: modern,
	// square or classic, from a fixed list.
	Controls string `json:"controls"`
}

type themeEffects struct {
	Glass   bool   `json:"glass"`
	Glow    bool   `json:"glow"`
	Pattern string `json:"pattern"`
	Motion  string `json:"motion"`
	// Particles is a drawing the app's own code makes (snow, rain...),
	// picked from a fixed list; a theme never brings its own.
	Particles string `json:"particles"`
	// Amount is how much of the particles, 0 to 100; 50 is the kind's own
	// count, and a person's Particle amount scales it again.
	Amount float64 `json:"amount"`
	// Logo is a decoration the app draws on its own mark (a Santa hat),
	// picked from a fixed list.
	Logo string `json:"logo"`
	// Size and Speed scale the particles (1 is the kind's own).
	Size  float64 `json:"size"`
	Speed float64 `json:"speed"`
	// Tint is the particles' colour: their own, the accent, the text colour,
	// or custom with TintColour.
	Tint       string `json:"tint"`
	TintColour string `json:"tintColour,omitempty"`
}

// ThemeNudge is one value the check changed: text too faint to read, or a
// colour it could not read at all.
type ThemeNudge struct {
	Mode string `json:"mode"`
	Key  string `json:"key"`
	From string `json:"from"`
	To   string `json:"to"`
}

type rgba [4]float64

var (
	themeRules   = loadThemeSchema()
	themeIDRe    = regexp.MustCompile(themeRules.IDPattern)
	builtIn      = loadBuiltIns()
	hexColourRe  = regexp.MustCompile(`^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	funcColourRe = regexp.MustCompile(`^(rgba?|hsla?)\(([^()]*)\)$`)
	colourPartRe = regexp.MustCompile(`^-?(\d+\.?\d*|\.\d+)(%|deg)?$`)
	colourSepRe  = regexp.MustCompile(`\s*[,/]\s*|\s+`)
)

var errThemeTooBig = errors.New("too big")

// BuiltInTheme is a built-in theme by id.
func BuiltInTheme(id string) (ThemeFile, bool) {
	for _, t := range builtIn {
		if t.ID == id {
			return t, true
		}
	}
	return ThemeFile{}, false
}

// CheckTheme cleans a theme file the way the web app does (lib/accounts/
// theme-file.ts): unknown keys dropped, colours parsed, numbers clamped,
// and text nudged until it reads at the minimum contrast.
func CheckTheme(b []byte) (ThemeFile, []ThemeNudge, error) {
	if len(b) > themeRules.MaxBytes {
		return ThemeFile{}, nil, errThemeTooBig
	}
	var raw map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&raw); err != nil || raw == nil {
		return ThemeFile{}, nil, errors.New("not a theme file")
	}
	id, _ := raw["id"].(string)
	id = strings.ToLower(strings.TrimSpace(id))
	if !themeIDRe.MatchString(id) {
		return ThemeFile{}, nil, errors.New("bad id")
	}
	name := themeText(raw["name"], themeRules.NameMax)
	if name == "" {
		return ThemeFile{}, nil, errors.New("no name")
	}
	ty, sh, ef := themeObj(raw["type"]), themeObj(raw["shape"]), themeObj(raw["effects"])
	t := ThemeFile{
		Format:      1,
		ID:          id,
		Name:        name,
		Author:      themeText(raw["author"], themeRules.AuthorMax),
		Version:     themeText(raw["version"], themeRules.VersionMax),
		Description: themeText(raw["description"], themeDescriptionMax),
		Type: themeType{
			Display:   themePick(ty["display"], themeRules.Type.Display),
			UI:        themePick(ty["ui"], themeRules.Type.UI),
			Weight:    math.Round(themeNum(ty["weight"], themeRules.Type.Weight)/100) * 100,
			Uppercase: themeBool(ty["uppercase"], themeRules.Type.Uppercase),
			Tracking:  math.Round(themeNum(ty["tracking"], themeRules.Type.Tracking)*1000) / 1000,
		},
		Shape: themeShape{
			Radius:   math.Round(themeNum(sh["radius"], themeRules.Shape.Radius)),
			Border:   math.Round(themeNum(sh["border"], themeRules.Shape.Border)),
			Shadow:   themePick(sh["shadow"], themeRules.Shape.Shadow),
			Controls: themePick(sh["controls"], themeRules.Shape.Controls),
		},
		Effects: themeEffects{
			Glass:     themeBool(ef["glass"], themeRules.Effects.Glass),
			Glow:      themeBool(ef["glow"], themeRules.Effects.Glow),
			Pattern:   themePick(ef["pattern"], themeRules.Effects.Pattern),
			Motion:    themePick(ef["motion"], themeRules.Effects.Motion),
			Particles: themePick(ef["particles"], themeRules.Effects.Particles),
			Amount:    jsRound(themeNum(ef["amount"], themeRules.Effects.Amount)),
			Logo:      themePick(ef["logo"], themeRules.Effects.Logo),
			Size:      jsRound(themeNum(ef["size"], themeRules.Effects.Size)*10) / 10,
			Speed:     jsRound(themeNum(ef["speed"], themeRules.Effects.Speed)*10) / 10,
			Tint:      themePick(ef["tint"], themeRules.Effects.Tint),
		},
	}
	if s, _ := raw["from"].(string); themeIDRe.MatchString(s) && s != id {
		t.From = s
	}
	if t.Effects.Tint == "custom" {
		if s, ok := ef["tintColour"].(string); ok {
			if c, ok := parseColour(s); ok {
				c[3] = 1
				t.Effects.TintColour = formatColour(c)
			}
		}
	}
	if c, _ := raw["contact"].(string); themeContactRe.MatchString(c) {
		t.Contact = string([]rune(c)[:min(len([]rune(c)), 200)])
	}
	if g, _ := raw["github"].(string); themeGitHubRe.MatchString(g) {
		t.GitHub = g
	}
	var nudged []ThemeNudge
	if m, ok := raw["light"].(map[string]any); ok {
		t.Light = themePalette(m, "light", &nudged)
	}
	if m, ok := raw["dark"].(map[string]any); ok {
		t.Dark = themePalette(m, "dark", &nudged)
	}
	if t.Light == nil && t.Dark == nil {
		return ThemeFile{}, nil, errors.New("no colours")
	}
	sec := func(name string) map[string]any {
		return cleanSection(themeObj(raw[name]), themeRules.Sections[name])
	}
	t.DisplayFont, t.Edge, t.Surface, t.Decor = sec("displayFont"), sec("edge"), sec("surface"), sec("decor")
	t.Particles, t.Backdrop, t.Sound = sec("particles"), sec("backdrop"), sec("sound")
	ov := map[string]any{}
	for _, mode := range []string{"light", "dark"} {
		m := map[string]any{}
		for _, name := range themeRules.Overridable {
			if c := cleanSection(themeObj(themeObj(themeObj(raw["overrides"])[mode])[name]), themeRules.Sections[name]); c != nil {
				m[name] = c
			}
		}
		if len(m) > 0 {
			ov[mode] = m
		}
	}
	if len(ov) > 0 {
		t.Overrides = ov
	}
	return t, nudged, nil
}

// parseColour reads a CSS colour written as hex, rgb() or hsl().
func parseColour(s string) (rgba, bool) {
	if len(s) > 48 {
		return rgba{}, false
	}
	v := strings.ToLower(strings.TrimSpace(s))
	if m := hexColourRe.FindStringSubmatch(v); m != nil {
		h := m[1]
		if len(h) <= 4 {
			var e strings.Builder
			for _, c := range h {
				e.WriteRune(c)
				e.WriteRune(c)
			}
			h = e.String()
		}
		n := func(i int) float64 { x, _ := strconv.ParseUint(h[i:i+2], 16, 8); return float64(x) }
		a := 1.0
		if len(h) == 8 {
			a = n(6) / 255
		}
		return rgba{n(0), n(2), n(4), a}, true
	}
	m := funcColourRe.FindStringSubmatch(v)
	if m == nil {
		return rgba{}, false
	}
	parts := colourSepRe.Split(strings.TrimSpace(m[2]), -1)
	if len(parts) != 3 && len(parts) != 4 {
		return rgba{}, false
	}
	for _, p := range parts {
		if !colourPartRe.MatchString(p) {
			return rgba{}, false
		}
	}
	val := func(p string, scale float64) float64 {
		f, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(p, "%"), "deg"), 64)
		if strings.HasSuffix(p, "%") {
			return f / 100 * scale
		}
		return f
	}
	a := 1.0
	if len(parts) == 4 {
		a = clampF(val(parts[3], 1), 0, 1)
	}
	if strings.HasPrefix(m[1], "rgb") {
		return rgba{jsRound(clampF(val(parts[0], 255), 0, 255)), jsRound(clampF(val(parts[1], 255), 0, 255)), jsRound(clampF(val(parts[2], 255), 0, 255)), a}, true
	}
	h := math.Mod(math.Mod(val(parts[0], 1), 360)+360, 360)
	r, g, b := hslRGB(h, clampF(val(parts[1], 1), 0, 1), clampF(val(parts[2], 1), 0, 1))
	return rgba{jsRound(r), jsRound(g), jsRound(b), a}, true
}

// formatColour writes #rrggbb, or rgb(r g b / n%) when see-through.
func formatColour(c rgba) string {
	if c[3] >= 1 {
		return fmt.Sprintf("#%02x%02x%02x", int(c[0]), int(c[1]), int(c[2]))
	}
	return fmt.Sprintf("rgb(%d %d %d / %d%%)", int(c[0]), int(c[1]), int(c[2]), int(jsRound(c[3]*100)))
}

// colourContrast is the WCAG contrast of two opaque colours.
func colourContrast(a, b rgba) float64 {
	x, y := luminance(a), luminance(b)
	return (math.Max(x, y) + 0.05) / (math.Min(x, y) + 0.05)
}

// nudgeColour lightens or darkens fg in 1% lightness steps until it
// reaches min on every bg.
func nudgeColour(fg rgba, bgs []rgba, min float64) rgba {
	lighter := luminance(bgs[0]) < 0.18
	h, s, l0 := rgbHSL(over(fg, bgs[0]))
	c := fg
	reads := func() bool {
		for _, b := range bgs {
			if colourContrast(over(c, b), b) < min {
				return false
			}
		}
		return true
	}
	for i := 1; i <= 100 && !reads(); i++ {
		step := float64(i) / 100
		if !lighter {
			step = -step
		}
		r, g, b := hslRGB(h, s, clampF(l0+step, 0, 1))
		c = rgba{jsRound(r), jsRound(g), jsRound(b), 1}
	}
	return c
}

func themePalette(raw map[string]any, mode string, nudged *[]ThemeNudge) map[string]string {
	base := builtIn[0].Light
	if mode == "dark" {
		base = builtIn[0].Dark
	}
	parsed := map[string]rgba{}
	for _, k := range themeRules.Palette {
		s, isStr := raw[k].(string)
		c, ok := parseColour(s)
		if _, there := raw[k]; !there && themeAutoParent[k] != "" {
			continue
		}
		if !isStr || !ok {
			c, _ = parseColour(base[k])
			if v, there := raw[k]; there {
				from := fmt.Sprint(v)
				if len(from) > 48 {
					from = from[:48]
				}
				*nudged = append(*nudged, ThemeNudge{mode, k, from, base[k]})
			}
		}
		parsed[k] = c
	}
	// The page colour is read as solid: a see-through one would show whatever is behind the app.
	page := parsed["bg"]
	page[3] = 1
	parsed["bg"] = page
	// Colours left out of the file follow their parent colour (the editor shows them as Auto).
	for _, k := range themeAutoKeys {
		if _, there := parsed[k]; !there {
			parsed[k] = autoColour(k, parsed, mode)
		}
	}
	// See-through surfaces (Glass) are read as they show: laid over the page colour.
	var bgs []rgba
	for _, k := range themeRules.ReadOn {
		bgs = append(bgs, over(parsed[k], page))
	}
	for _, k := range themeRules.MustRead {
		fixed := nudgeColour(parsed[k], bgs, themeRules.MinContrast)
		if fixed != parsed[k] {
			*nudged = append(*nudged, ThemeNudge{mode, k, formatColour(parsed[k]), formatColour(fixed)})
		}
		parsed[k] = fixed
	}
	out := map[string]string{}
	for _, k := range themeRules.Palette {
		out[k] = formatColour(parsed[k])
	}
	return out
}

func over(c, bg rgba) rgba {
	if c[3] >= 1 {
		return rgba{c[0], c[1], c[2], 1}
	}
	a := c[3]
	return rgba{jsRound(c[0]*a + bg[0]*(1-a)), jsRound(c[1]*a + bg[1]*(1-a)), jsRound(c[2]*a + bg[2]*(1-a)), 1}
}

func luminance(c rgba) float64 {
	f := func(v float64) float64 {
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c[0]) + 0.7152*f(c[1]) + 0.0722*f(c[2])
}

func rgbHSL(c rgba) (float64, float64, float64) {
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	s := d / (mx + mn)
	if l > 0.5 {
		s = d / (2 - mx - mn)
	}
	var h float64
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

func hslRGB(h, s, l float64) (float64, float64, float64) {
	a := s * math.Min(l, 1-l)
	f := func(n float64) float64 {
		k := math.Mod(n+h/30, 12)
		return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
	}
	return f(0) * 255, f(8) * 255, f(4) * 255
}

// jsRound rounds halves up, as the web app's Math.round does.
func jsRound(v float64) float64 { return math.Floor(v + 0.5) }

func clampF(v, lo, hi float64) float64 { return math.Min(hi, math.Max(lo, v)) }

func themeText(v any, max int) string {
	s, _ := v.(string)
	// Control and hidden format characters never reach the page.
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || r == '<' || r == '>' {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	if len(r) > max {
		r = r[:max]
	}
	return strings.TrimSpace(string(r))
}

// ThemeCredit cleans an author and description that came from outside a
// theme file, by the same rules as the ones inside it.
func ThemeCredit(author, description any) (string, string) {
	return themeText(author, themeRules.AuthorMax), themeText(description, themeDescriptionMax)
}

func themePick(v any, list []string) string {
	s, _ := v.(string)
	for _, x := range list {
		if x == s {
			return s
		}
	}
	return list[0]
}

func themeNum(v any, lim []float64) float64 {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return lim[2]
	}
	return clampF(f, lim[0], lim[1])
}

func themeBool(v any, def bool) bool {
	b, ok := v.(bool)
	if !ok {
		return def
	}
	return b
}

func themeObj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// cleanSection keeps the keys of raw that spec knows and whose values check
// out; nil when none do.
func cleanSection(raw map[string]any, spec map[string]any) map[string]any {
	if raw == nil || spec == nil {
		return nil
	}
	out := map[string]any{}
	for k, sv := range spec {
		v, there := raw[k]
		if !there {
			continue
		}
		if c, ok := cleanValue(v, sv); ok {
			out[k] = c
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var (
	themeAssetPathRe = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,31}/)?[a-z0-9][a-z0-9_-]{0,63}\.([a-z0-9]{2,5})$`)
	themeDirRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}/$`)
)

func cleanValue(v, spec any) (any, bool) {
	switch s := spec.(type) {
	case bool:
		b, ok := v.(bool)
		return b, ok
	case map[string]any:
		c := cleanSection(themeObj(v), s)
		return c, c != nil
	case []any:
		if len(s) == 0 {
			return nil, false
		}
		if _, isStr := s[0].(string); isStr {
			str, _ := v.(string)
			for _, x := range s {
				if x == str {
					return str, true
				}
			}
			return nil, false
		}
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || len(s) != 3 {
			return nil, false
		}
		lo, _ := s[0].(float64)
		hi, _ := s[1].(float64)
		return jsRound(clampF(f, lo, hi)*1000) / 1000, true
	case string:
		str, ok := v.(string)
		if !ok {
			return nil, false
		}
		switch {
		case s == "colour":
			c, ok := parseColour(str)
			if !ok {
				return nil, false
			}
			return formatColour(c), true
		case s == "dir":
			return str, themeDirRe.MatchString(str)
		case strings.HasPrefix(s, "text:"):
			n, _ := strconv.Atoi(strings.TrimPrefix(s, "text:"))
			t := themeText(str, n)
			return t, t != ""
		case strings.HasPrefix(s, "asset:"):
			return str, ThemeAssetOK(str, strings.TrimPrefix(s, "asset:"))
		}
	}
	return nil, false
}

// ThemeAssetOK reports whether p is a file a theme may name for kind
// (image, video, font or audio): relative, at most one folder deep, plain
// lowercase names, and an extension from the schema's list for that kind.
func ThemeAssetOK(p, kind string) bool {
	m := themeAssetPathRe.FindStringSubmatch(p)
	if m == nil {
		return false
	}
	for _, ext := range themeRules.Assets[kind] {
		if m[2] == ext {
			return true
		}
	}
	return false
}

func loadThemeSchema() themeSchema {
	b, err := themeFiles.ReadFile("themes/schema.json")
	if err != nil {
		panic("themes/schema.json: " + err.Error())
	}
	var s themeSchema
	if err := json.Unmarshal(b, &s); err != nil {
		panic("themes/schema.json: " + err.Error())
	}
	return s
}

// builtInIDs is the built-in themes in picker order, HolyArrs first. The web
// app keeps the same order in lib/accounts/theme-file.ts (and app.html for the
// first paint). A saved pick of an id no longer here falls back to the server
// default.
var builtInIDs = []string{"holyarrs"}

func loadBuiltIns() []ThemeFile {
	var out []ThemeFile
	for _, id := range builtInIDs {
		b, err := themeFiles.ReadFile("themes/" + id + ".json")
		if err != nil {
			panic("themes/" + id + ".json: " + err.Error())
		}
		var t ThemeFile
		if err := json.Unmarshal(b, &t); err != nil {
			panic("themes/" + id + ".json: " + err.Error())
		}
		out = append(out, t)
	}
	return out
}

// themeDescriptionMax is the longest About text a theme may carry.
const themeDescriptionMax = 300

// themeGitHubRe is a GitHub name, never an address.
var themeGitHubRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

var themeContactRe = regexp.MustCompile(`^(https://\S+|[^\s@]+@[^\s@]+\.[^\s@]+)$`)

// themeAutoKeys are the colours that follow a parent colour unless the theme
// sets them, worked out in this order.
var themeAutoKeys = []string{"accent-text", "on-accent", "line-strong", "surface-3", "scrim", "inverse"}

var themeAutoParent = map[string]string{"accent-text": "accent", "on-accent": "accent", "line-strong": "line", "surface-3": "surface-2", "scrim": "bg", "inverse": "text"}

// autoColour works out an automatic colour from the rest of the palette, the
// same way the web app does.
func autoColour(key string, p map[string]rgba, mode string) rgba {
	g := func(k string) rgba {
		if c, ok := p[k]; ok {
			return c
		}
		return rgba{0, 0, 0, 1}
	}
	var c rgba
	switch key {
	case "accent-text":
		page := g("bg")
		page[3] = 1
		var bgs []rgba
		for _, k := range themeRules.ReadOn {
			b, ok := p[k]
			if k == "bg" || !ok {
				b = page
			}
			bgs = append(bgs, over(b, page))
		}
		c = nudgeColour(g("accent"), bgs, themeRules.MinContrast)
	case "on-accent":
		a := g("accent")
		fill := rgba{a[0] * 0.88, a[1] * 0.88, a[2] * 0.88, 1}
		c = rgba{255, 255, 255, 1}
		if colourContrast(rgba{0, 0, 0, 1}, fill) > colourContrast(rgba{255, 255, 255, 1}, fill) {
			c = rgba{0, 0, 0, 1}
		}
	case "line-strong":
		l := g("line")
		c = rgba{l[0], l[1], l[2], math.Min(1, l[3]*2)}
	case "surface-3":
		s2, t := g("surface-2"), g("text")
		c = rgba{s2[0] + (t[0]-s2[0])*0.05, s2[1] + (t[1]-s2[1])*0.05, s2[2] + (t[2]-s2[2])*0.05, s2[3]}
	case "scrim":
		b, k, a := g("bg"), 0.15, 0.4
		if mode == "dark" {
			k, a = 0.25, 0.6
		}
		c = rgba{b[0] * k, b[1] * k, b[2] * k, a}
	case "inverse":
		t := g("text")
		c = rgba{t[0], t[1], t[2], 1}
	default:
		c = rgba{0, 0, 0, 1}
	}
	return rgba{jsRound(c[0]), jsRound(c[1]), jsRound(c[2]), c[3]}
}
