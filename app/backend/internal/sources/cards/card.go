// Package cards loads and checks a site card, and builds its search request.
package cards

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// Version is the card format this code understands. HolyArrs skips cards
// with a higher number, so older installs never break on newer cards.
const Version = 1

// MaxBytes is the largest card file.
const MaxBytes = 32 << 10

// Card is one site, as data.
type Card struct {
	Schema    string   `json:"$schema,omitempty"`
	Format    int      `json:"format"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	About     string   `json:"about"`
	Languages []string `json:"languages"`
	Kinds     []string `json:"kinds"`
	Private   bool     `json:"private"`
	Addresses []string `json:"addresses"`
	SignIn    SignIn   `json:"sign_in"`
	Pacing    Pacing   `json:"pacing"`
	Search    Request  `json:"search"`
	// SearchText says what {text} holds: "" (title with the episode or
	// year), "title", "episode_number" (Show 05) or "imdb" (the IMDb id,
	// else the title).
	SearchText  string              `json:"search_text,omitempty"`
	Latest      *Request            `json:"latest,omitempty"`
	Categories  map[string][]string `json:"categories,omitempty"`
	Reader      readers.Spec        `json:"reader"`
	Maintainers []string            `json:"maintainers"`
}

// SignIn says what a person gives HolyArrs for this site. The values go
// into HolyArrs' secret store, never into the card.
type SignIn struct {
	Type string `json:"type"` // none, key, cookie
}

// Pacing keeps HolyArrs gentle with the site.
type Pacing struct {
	GapMS     int `json:"gap_ms"`
	PerHour   int `json:"per_hour"`
	TimeoutMS int `json:"timeout_ms"`
}

// Request is how to ask the site. Path, body and headers may hold slots
// such as {text}; see Slots.
type Request struct {
	Method  string            `json:"method,omitempty"` // GET (default) or POST
	Path    string            `json:"path"`
	Body    json.RawMessage   `json:"body,omitempty"` // JSON body for POST
	Headers map[string]string `json:"headers,omitempty"`
}

// Slots are the names a request may use.
var Slots = []string{"text", "imdb", "imdb_number", "tmdb", "tvdb", "season", "episode", "category", "categories", "key", "cookie", "page", "limit"}

// Kinds are the kinds of media a site can hold.
var Kinds = []string{"movie", "tv", "music", "book"}

var idRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
var slotRe = regexp.MustCompile(`\{([a-z_]+)\}`)

// Load reads and checks a card file.
func Load(path string) (*Card, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads and checks a card. Unknown keys are refused, so a typo
// never goes unnoticed.
func Parse(b []byte) (*Card, error) {
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("the card is %d KB; the most is %d KB", len(b)>>10, MaxBytes>>10)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var c Card
	if err := d.Decode(&c); err != nil {
		return nil, fmt.Errorf("not a card: %w", err)
	}
	if err := c.Check(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Check lists every problem it finds, not just the first.
func (c *Card) Check() error {
	var errs []error
	bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if c.Format != Version {
		bad("format must be %d", Version)
	}
	if !idRe.MatchString(c.ID) {
		bad("id %q: use 1-40 lowercase letters, numbers and dashes", c.ID)
	}
	if strings.TrimSpace(c.Name) == "" || len(c.Name) > 60 {
		bad("name: 1-60 characters")
	}
	if strings.TrimSpace(c.About) == "" || len(c.About) > 160 {
		bad("about: one short line, up to 160 characters")
	}
	if len(c.Languages) == 0 {
		bad(`languages: at least one, such as "en"`)
	}
	if len(c.Kinds) == 0 {
		bad("kinds: at least one of %s", strings.Join(Kinds, ", "))
	}
	for _, k := range c.Kinds {
		if !has(Kinds, k) {
			bad("kinds: %q is not one of %s", k, strings.Join(Kinds, ", "))
		}
	}
	if len(c.Addresses) == 0 {
		bad("addresses: at least one")
	}
	for _, a := range c.Addresses {
		u, err := url.Parse(a)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(a, "/") {
			bad("addresses: %q must be https://host or https://host/path, with no / at the end", a)
		}
	}
	switch c.SignIn.Type {
	case "none":
		if c.Private {
			bad("sign_in: a private site needs a sign-in type")
		}
	case "key", "cookie":
	default:
		bad(`sign_in.type: "none", "key" or "cookie"`)
	}
	if c.Pacing.GapMS < 500 || c.Pacing.GapMS > 600000 {
		bad("pacing.gap_ms: 500 to 600000")
	}
	if c.Pacing.PerHour < 1 || c.Pacing.PerHour > 3600 {
		bad("pacing.per_hour: 1 to 3600")
	}
	if c.Pacing.TimeoutMS < 2000 || c.Pacing.TimeoutMS > 60000 {
		bad("pacing.timeout_ms: 2000 to 60000")
	}
	need := map[string]bool{}
	checkReq := func(name string, r *Request) {
		if r.Method != "" && r.Method != "GET" && r.Method != "POST" {
			bad("%s.method: GET or POST", name)
		}
		if !strings.HasPrefix(r.Path, "/") {
			bad("%s.path: starts with /", name)
		}
		if len(r.Body) > 0 && r.Method != "POST" {
			bad("%s.body: only for POST", name)
		}
		texts := []string{r.Path, string(r.Body)}
		for k, v := range r.Headers {
			texts = append(texts, v)
			if strings.EqualFold(k, "host") || strings.EqualFold(k, "content-length") {
				bad("%s.headers: %s is set by HolyArrs", name, k)
			}
		}
		for _, t := range texts {
			for _, m := range slotRe.FindAllStringSubmatch(t, -1) {
				if !has(Slots, m[1]) {
					bad("%s: unknown slot {%s} (known: %s)", name, m[1], strings.Join(Slots, ", "))
				}
				need[m[1]] = true
			}
		}
	}
	if !has([]string{"", "title", "episode_number", "imdb"}, c.SearchText) {
		bad(`search_text: "title", "episode_number" or "imdb"`)
	}
	checkReq("search", &c.Search)
	if !strings.Contains(c.Search.Path+string(c.Search.Body), "{text}") && !strings.Contains(c.Search.Path+string(c.Search.Body), "{imdb") {
		bad("search: needs {text} or {imdb} somewhere")
	}
	if c.Latest != nil {
		checkReq("latest", c.Latest)
	}
	if need["key"] && c.SignIn.Type != "key" {
		bad(`{key} needs sign_in.type "key"`)
	}
	if need["cookie"] && c.SignIn.Type != "cookie" {
		bad(`{cookie} needs sign_in.type "cookie"`)
	}
	if c.SignIn.Type == "key" && !need["key"] {
		bad(`sign_in.type "key" but no request uses {key}`)
	}
	if c.SignIn.Type == "cookie" && !need["cookie"] {
		bad(`sign_in.type "cookie" but no request uses {cookie}`)
	}
	for k := range c.Categories {
		if !has(c.Kinds, k) {
			bad("categories: %q is not one of this card's kinds", k)
		}
	}
	if (need["category"] || need["categories"]) && len(c.Categories) == 0 {
		bad("{category} needs a categories list")
	}
	if len(c.Maintainers) == 0 {
		bad("maintainers: at least one GitHub name")
	}
	if len(c.Addresses) > 0 {
		if _, err := readers.Compile(c.Reader, c.Addresses[0]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Query is what HolyArrs is looking for.
type Query struct {
	Text            string
	IMDb            string // tt0111161
	TMDB, TVDB      string
	Season, Episode int
	Kind            string // movie, tv, music, book
	// Kinds asks for several at once, as a newest list does.
	Kinds       []string
	Key, Cookie string // from the secret store
	Page, Limit int
}

// Built is a request ready to send.
type Built struct {
	Method, URL string
	Body        []byte
	Headers     map[string]string
}

// Build fills a request for one address.
func (c *Card) Build(r *Request, address string, q Query) (Built, error) {
	vals := c.values(q)
	fill := func(s string, esc func(string) string) string {
		return slotRe.ReplaceAllStringFunc(s, func(m string) string {
			// Each value is escaped on its own and joined with a plain comma,
			// as sites write a list of category ids in a path: 8,9 not 8%2C9.
			parts := vals[m[1:len(m)-1]]
			out := make([]string, len(parts))
			for i, v := range parts {
				out[i] = esc(v)
			}
			return strings.Join(out, ",")
		})
	}
	path, query, hasQ := strings.Cut(r.Path, "?")
	path = fill(path, url.PathEscape)
	if hasQ {
		path += "?" + fill(query, url.QueryEscape)
	}
	out := Built{Method: r.Method, URL: address + dropEmpty(path), Headers: map[string]string{}}
	if out.Method == "" {
		out.Method = "GET"
	}
	for k, v := range r.Headers {
		out.Headers[k] = slotRe.ReplaceAllStringFunc(v, func(m string) string { return strings.Join(vals[m[1:len(m)-1]], ",") })
	}
	if len(r.Body) > 0 {
		var body any
		if err := json.Unmarshal(r.Body, &body); err != nil {
			return out, err
		}
		b, err := json.Marshal(fillJSON(body, vals))
		if err != nil {
			return out, err
		}
		out.Body = b
		out.Headers["Content-Type"] = "application/json"
	}
	return out, nil
}

func (c *Card) values(q Query) map[string][]string {
	v := map[string][]string{"text": {q.Text}, "key": {q.Key}, "cookie": {q.Cookie}, "tmdb": {q.TMDB}, "tvdb": {q.TVDB}}
	if n := readers.IMDb(q.IMDb); n != "" {
		v["imdb_number"] = []string{fmt.Sprintf("%07s", n)}
		v["imdb"] = []string{fmt.Sprintf("tt%07s", n)}
	}
	if q.Season > 0 {
		v["season"] = []string{strconv.Itoa(q.Season)}
	}
	if q.Episode > 0 {
		v["episode"] = []string{strconv.Itoa(q.Episode)}
	}
	if q.Page > 0 {
		v["page"] = []string{strconv.Itoa(q.Page)}
	}
	if q.Limit > 0 {
		v["limit"] = []string{strconv.Itoa(q.Limit)}
	}
	var cats []string
	for _, k := range append([]string{q.Kind}, q.Kinds...) {
		for _, id := range c.Categories[k] {
			if !has(cats, id) {
				cats = append(cats, id)
			}
		}
	}
	if len(cats) > 0 {
		v["categories"] = cats
		v["category"] = cats[:1]
	}
	return v
}

// fillJSON puts values into a body. A string that is only a slot takes the
// value's own type: numbers stay numbers, {categories} becomes a list, and
// an empty slot removes its key.
func fillJSON(v any, vals map[string][]string) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if f := fillJSON(e, vals); f != nil {
				out[k] = f
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			if f := fillJSON(e, vals); f != nil {
				out = append(out, f)
			}
		}
		return out
	case string:
		if m := slotRe.FindStringSubmatch(x); m != nil && m[0] == x {
			got := vals[m[1]]
			if len(got) == 0 || (len(got) == 1 && got[0] == "") {
				return nil
			}
			typed := make([]any, len(got))
			for i, s := range got {
				typed[i] = s
				if n, err := strconv.ParseInt(s, 10, 64); err == nil && numeric[m[1]] {
					typed[i] = n
				}
			}
			if m[1] == "categories" {
				return typed
			}
			return typed[0]
		}
		return slotRe.ReplaceAllStringFunc(x, func(m string) string { return strings.Join(vals[m[1:len(m)-1]], ",") })
	}
	return v
}

// numeric slots are sent as numbers in a JSON body when they look like
// one (category ids included); all others, such as {key}, stay text.
var numeric = map[string]bool{"season": true, "episode": true, "page": true, "limit": true, "imdb_number": true, "tmdb": true, "tvdb": true, "category": true, "categories": true}

// dropEmpty removes query pairs whose value came out empty, so an unused
// slot such as {imdb} does not send "imdb=".
func dropEmpty(p string) string {
	path, query, ok := strings.Cut(p, "?")
	if !ok {
		return p
	}
	var keep []string
	for _, kv := range strings.Split(query, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok && v == "" && k != "" {
			continue
		}
		keep = append(keep, kv)
	}
	if len(keep) == 0 {
		return path
	}
	return path + "?" + strings.Join(keep, "&")
}

func has(list []string, s string) bool { return slices.Contains(list, s) }
