package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/HolyArrs/holyarrs/app/backend/internal/alerts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles"
)

// EnvConfigFile names the file that describes this install's setup.
const EnvConfigFile = "HOLYARRS_CONFIG_FILE"

// maxConfigFile and maxConfigValue cap the file and a from_file value.
const (
	maxConfigFile  = 1 << 20
	maxConfigValue = 64 << 10
)

// The one-key maps that stand for another value.
const (
	refEnv       = "from_env"
	refFile      = "from_file"
	refFolder    = "id_of_folder"
	refPickRules = "id_of_pick_rules"
)

// section is one list in the file: items that are added, or changed when one
// with the same match value is there already.
type section struct {
	name  string // key in the file
	path  string // API address of the list
	list  string // key of the items in the list's answer
	match string // field that says two items are the same one
	in    any    // the body of an add
	edit  any    // the body of a change, when it takes fewer fields
}

// sections are in the order they are applied: what others point at first.
var sections = []section{
	{name: "pick_rules", path: "/api/v1/pick-rules", list: "pick_rules", match: "name", in: library.PickRulesInput{}},
	{name: "library_folders", path: "/api/v1/library-folders", list: "library_folders", match: "path", in: library.FolderInput{}, edit: library.FolderChange{}},
	{name: "downloaders", path: "/api/v1/downloaders", list: "downloaders", match: "name", in: downloads.Input{}},
	{name: "sources", path: "/api/v1/sources", list: "sources", match: "name", in: sources.Input{}},
	{name: "media_servers", path: "/api/v1/media-servers", list: "media_servers", match: "name", in: mediaservers.Input{}},
	{name: "subtitle_sites", path: "/api/v1/subtitle-sites", list: "sites", match: "name", in: subtitles.SiteInput{}},
	{name: "alerts", path: "/api/v1/alerts", list: "alerts", match: "name", in: alerts.Input{}},
	{name: "outside_lists", path: "/api/v1/outside-lists", list: "outside_lists", match: "name", in: requests.OutsideListInput{}},
}

// setting is one block under settings.
type setting struct {
	name string
	path string
	// whole: a save replaces everything, so the saved values are read first
	// and the file's are laid over them.
	whole bool
	in    any    // checked for unknown keys; nil: not checked here
	get   string // where the saved values are read, when not at path
}

// settingsList is in the order it is applied; metadata goes first, as later
// lookups use it.
var settingsList = []setting{
	{name: "metadata"},
	{name: "naming", in: mediafiles.NamingSettings{}},
	{name: "files", in: importer.FileRules{}},
	{name: "release-gate", whole: true, in: library.GateDefaults{}},
	{name: "side-files", whole: true, in: importer.SideFiles{}},
	{name: "import-folders", whole: true},
	{name: "shows"},
	{name: "music"},
	{name: "search"},
	{name: "downloaders", whole: true, in: downloads.DownloaderSettings{}},
	{name: "subtitles"},
	{name: "subtitles/translator"},
	{name: "asks"},
	{name: "title-defaults"},
	{name: "default-tracks"},
	{name: "plex-labels"},
	{name: "watch-history"},
	{name: "alerts"},
	{name: "health", whole: true, in: health.Settings{}},
	{name: "ui"},
	{name: "theme", whole: true},
	{name: "ai"},
	{name: "old-app-api"},
	{name: "hands-off"},
	{name: "proxy", whole: true},
	{name: "trakt-key"},
	{name: "trakt-token"},
	{name: "simkl-key"},
	{name: "mdblist-key"},
	{name: "backups", path: "/api/v1/backups/settings", get: "/api/v1/backups"},
	{name: "sign-in", path: "/api/v1/auth/settings"},
}

func (s setting) readAddress() string {
	if s.get != "" {
		return s.get
	}
	return s.address()
}

func (s setting) address() string {
	if s.path != "" {
		return s.path
	}
	return "/api/v1/settings/" + s.name
}

// ConfigFile is a setup file, read and checked, with its secrets looked up.
type ConfigFile struct {
	// FinishSetup marks the first-run wizard done once the file is applied.
	FinishSetup bool

	lists    map[string][]map[string]any
	settings map[string]map[string]any
	// secretItems holds the maps that had a secret looked up into them.
	secretItems map[string]bool
	hidden      []string
}

// ReadConfigFile reads the file at path, refusing keys it does not know and
// looking up every from_env and from_file value. No error holds a value.
func ReadConfigFile(path string) (*ConfigFile, error) {
	data, err := readRegular(path, maxConfigFile)
	if err != nil {
		return nil, fmt.Errorf("%s: the file %q %w", EnvConfigFile, path, err)
	}
	c, err := parseConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvConfigFile, err)
	}
	return c, nil
}

func parseConfig(data []byte) (*ConfigFile, error) {
	var tree map[string]any
	dec := yaml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	if err := dec.Decode(&tree); err != nil && !errors.Is(err, io.EOF) {
		return nil, yamlError(err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file holds more than one YAML document")
	}
	if v, ok := tree["version"].(int); !ok || v != 1 {
		return nil, errors.New("the file needs the line: version: 1")
	}
	c := &ConfigFile{FinishSetup: true, lists: map[string][]map[string]any{}, settings: map[string]map[string]any{}, secretItems: map[string]bool{}}
	for key, value := range tree {
		switch {
		case key == "version":
		case key == "finish_setup":
			b, ok := value.(bool)
			if !ok {
				return nil, errors.New("finish_setup is true or false")
			}
			c.FinishSetup = b
		case key == "settings":
			if err := c.readSettings(value); err != nil {
				return nil, err
			}
		default:
			i := slices.IndexFunc(sections, func(s section) bool { return s.name == key })
			if i < 0 {
				return nil, fmt.Errorf("unknown key %q", key)
			}
			if err := c.readList(sections[i], value); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

func (c *ConfigFile) readSettings(value any) error {
	m, ok := value.(map[string]any)
	if !ok {
		return errors.New("settings holds one block per settings page")
	}
	for name, v := range m {
		i := slices.IndexFunc(settingsList, func(s setting) bool { return s.name == name })
		if i < 0 {
			return fmt.Errorf("unknown key settings.%s", name)
		}
		where := "settings." + name
		body, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s holds keys and values", where)
		}
		if err := c.lookUp(where, where, body); err != nil {
			return err
		}
		if isRef(body) {
			return fmt.Errorf("%s holds keys and values", where)
		}
		if err := checkKeys(where, body, settingsList[i].in); err != nil {
			return err
		}
		c.settings[name] = body
	}
	return nil
}

func (c *ConfigFile) readList(s section, value any) error {
	items, ok := value.([]any)
	if !ok && value != nil {
		return fmt.Errorf("%s is a list", s.name)
	}
	seen := map[string]bool{}
	for n, v := range items {
		where := fmt.Sprintf("%s entry %d", s.name, n+1)
		body, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s holds keys and values", where)
		}
		if err := c.lookUp(where, itemKey(s.name, n), body); err != nil {
			return err
		}
		id, _ := body[s.match].(string)
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("%s needs %s", where, s.match)
		}
		if seen[id] {
			return fmt.Errorf("%s repeats the %s of an earlier entry", where, s.match)
		}
		seen[id] = true
		if err := checkKeys(where, body, s.in); err != nil {
			return err
		}
		c.lists[s.name] = append(c.lists[s.name], body)
	}
	return nil
}

func itemKey(section string, n int) string { return fmt.Sprintf("%s/%d", section, n) }

// secretName matches the keys that hold a secret, which HolyArrs never gives
// back. privateName matches what is only kept out of the log: an address can
// carry a key.
var (
	secretName  = regexp.MustCompile(`(?i)(secret|password|smtp_pass|token|api_key|user_key|^keys?$)`)
	privateName = regexp.MustCompile(`(?i)(^url$|^proxy$|webhook|chat_id|topic)`)
)

// lookUp puts the values of from_env and from_file in place, and collects
// everything that must never reach the log. item names the entry the values
// belong to.
func (c *ConfigFile) lookUp(where, item string, m map[string]any) error {
	for k, v := range m {
		at := where + "." + k
		switch x := v.(type) {
		case map[string]any:
			got, isRef, err := external(at, x)
			if err != nil {
				return err
			}
			if isRef {
				m[k] = got
				c.hide(got)
				c.secretItems[item] = true
				continue
			}
			if err := c.lookUp(at, item, x); err != nil {
				return err
			}
		case []any:
			for i, it := range x {
				mm, ok := it.(map[string]any)
				if !ok {
					continue
				}
				got, isRef, err := external(at, mm)
				if err != nil {
					return err
				}
				if isRef {
					x[i] = got
					c.hide(got)
					c.secretItems[item] = true
				} else if err := c.lookUp(at, item, mm); err != nil {
					return err
				}
			}
		case string:
			if x == "" || x == secrets.Masked {
				continue
			}
			// Every value under "keys" is one.
			if secretName.MatchString(k) || strings.Contains(where, ".keys") {
				c.hide(x)
				c.secretItems[item] = true
			} else if privateName.MatchString(k) {
				c.hide(x)
			}
		}
	}
	return nil
}

// Summary counts what the file holds, for check-config.
func (c *ConfigFile) Summary() string {
	var parts []string
	for _, s := range sections {
		if n := len(c.lists[s.name]); n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, s.name))
		}
	}
	if n := len(c.settings); n > 0 {
		parts = append(parts, fmt.Sprintf("%d settings blocks", n))
	}
	if len(parts) == 0 {
		return "nothing to apply"
	}
	return strings.Join(parts, ", ")
}

func (c *ConfigFile) hide(v string) {
	if len(v) >= 3 {
		c.hidden = append(c.hidden, v)
		// Longest first, so a value inside another never leaves a part behind.
		slices.SortFunc(c.hidden, func(a, b string) int { return len(b) - len(a) })
	}
}

// Redact takes every secret of the file out of msg.
func (c *ConfigFile) Redact(msg string) string {
	for _, v := range c.hidden {
		msg = strings.ReplaceAll(msg, v, "[hidden]")
	}
	return msg
}

// external reads a from_env or from_file map; isRef is false for any other.
func external(at string, m map[string]any) (value string, isRef bool, err error) {
	if len(m) != 1 {
		return "", false, nil
	}
	if v, ok := m[refEnv]; ok {
		name, _ := v.(string)
		if value = os.Getenv(name); value == "" {
			return "", true, fmt.Errorf("%s: the variable %q is not set or is empty", at, name)
		}
		return value, true, nil
	}
	if v, ok := m[refFile]; ok {
		path, _ := v.(string)
		b, err := readRegular(path, maxConfigValue)
		if err != nil {
			return "", true, fmt.Errorf("%s: the file %q %w", at, path, err)
		}
		if value = startup.FileValue(b); value == "" {
			return "", true, fmt.Errorf("%s: the file %q is empty", at, path)
		}
		return value, true, nil
	}
	return "", false, nil
}

// readRegular reads a plain file; a pipe or a device would hold the start.
func readRegular(path string, max int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("is not a regular file")
	}
	var b []byte
	if err == nil {
		var f *os.File
		if f, err = os.Open(path); err == nil {
			defer f.Close()
			b, err = io.ReadAll(io.LimitReader(f, max+1))
		}
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	if err != nil {
		return nil, fmt.Errorf("cannot be read: %w", err)
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("is over %d bytes", max)
	}
	return b, nil
}

var yamlLine = regexp.MustCompile(`line \d+`)

// yamlError keeps only the line: the parser's own words can quote the file.
func yamlError(err error) error {
	if line := yamlLine.FindString(err.Error()); line != "" {
		return fmt.Errorf("the file is not valid YAML (%s)", line)
	}
	return errors.New("the file is not valid YAML, or is not a list of keys")
}

// checkKeys refuses keys and kinds of value that shape does not take, so a
// typo stops the start instead of being dropped in silence.
func checkKeys(where string, body map[string]any, shape any) error {
	if shape == nil {
		return nil
	}
	b, err := json.Marshal(standIns(body))
	if err != nil {
		return fmt.Errorf("%s cannot be read", where)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	err = dec.Decode(reflect.New(reflect.TypeOf(shape)).Interface())
	if err == nil {
		return nil
	}
	if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return fmt.Errorf("%s: unknown key %s", where, name)
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		return fmt.Errorf("%s: %s has the wrong kind of value", where, te.Field)
	}
	return fmt.Errorf("%s has a value of the wrong kind", where)
}

// isRef says m stands for the id of a folder or of Pick rules.
func isRef(m map[string]any) bool {
	return len(m) == 1 && (m[refFolder] != nil || m[refPickRules] != nil)
}

// standIns puts a number where an id is looked up later.
func standIns(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if isRef(x) {
			return 1
		}
		out := map[string]any{}
		for k, v := range x {
			out[k] = standIns(v)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			out[i] = standIns(v)
		}
		return out
	}
	return v
}
