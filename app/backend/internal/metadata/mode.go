package metadata

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// Mode says where details come from: the HolyArrs metadata server (the
// default), the owner's own keys (the server is never contacted), or off
// (no lookups at all; Library, downloads and requests keep working).
type Mode string

const (
	ModeServer Mode = "full"
	ModeOwn    Mode = "own"
	ModeOff    Mode = "off"
)

// EnvMode names the Docker setting for the mode: full, own or off. Any other
// value turns lookups off and Health names the value.
const EnvMode = "HOLYARRS_METADATA_MODE"

// ModeGroup and ModeKey are the settings row for the mode picked in
// Settings. A missing row means the metadata server.
const ModeGroup, ModeKey = "this_app", "metadata_mode"

// ExtrasKey is the row, in ModeGroup, for the extras Your own keys gets from
// the HolyArrs server: a comma list of ExtraIDs ("on" from older versions
// means all of them). A missing row means none.
const ExtrasKey = "metadata_extras"

// ExtraIDs are the server-only sources Your own keys can tick one by one.
var ExtraIDs = []string{"streaming", "charts", "wiki", "anime"}

// ParseExtras reads a list of extras loosely (comma, plus or space between
// them; "on", "true", "1", "all" or "extras" mean all of them). bad holds the
// parts it does not know.
func ParseExtras(raw string) (ids []string, bad []string) {
	on := map[string]bool{}
	for _, p := range strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool { return r == ',' || r == '+' || r == ' ' || r == ';' }) {
		switch {
		case p == "on" || p == "true" || p == "1" || p == "all" || p == "extras" || p == "yes":
			for _, id := range ExtraIDs {
				on[id] = true
			}
		case p == "off" || p == "false" || p == "0" || p == "none" || p == "no":
		case slices.Contains(ExtraIDs, p):
			on[p] = true
		default:
			bad = append(bad, p)
		}
	}
	for _, id := range ExtraIDs {
		if on[id] {
			ids = append(ids, id)
		}
	}
	return ids, bad
}

// ErrSourceOff means the lookup is off on this install (the mode keeps it
// from going out). It is never sent anywhere.
var ErrSourceOff = errors.New("this lookup is off on this install")

// ErrModeLocked means the Docker settings set the mode, so Settings cannot.
var ErrModeLocked = errors.New("set by your Docker settings")

// ParseMode reads a mode loosely (case, spaces and a few other spellings).
// ok is false for anything it does not know.
func ParseMode(raw string) (Mode, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	// "own+streaming+wiki": the extras after the first + are read apart.
	if i := strings.Index(v, "+"); i >= 0 && v[:i] != "" {
		if head, ok := ParseMode(v[:i]); ok {
			return head, true
		}
	}
	v = strings.NewReplacer("-", "", "_", "", " ", "", "+", "").Replace(v)
	switch v {
	case "full", "server", "holyarrs", "holyarrsserver", "on", "default":
		return ModeServer, true
	case "own", "ownkeys", "keys", "yourownkeys", "mykeys", "ownextras", "ownkeysextras":
		return ModeOwn, true
	case "off", "none", "disabled", "false", "0":
		return ModeOff, true
	}
	return ModeOff, false
}

// Modes holds the current mode. The Docker setting, when there is one, wins
// and locks the picker; otherwise the stored setting applies, and a change
// applies at once (no restart).
type Modes struct {
	env    Mode
	envSet bool
	bad    string
	cur    atomic.Value // Mode
	// extras: what Your own keys also asks the server for (ExtraIDs).
	extras atomic.Value // []string
	// OnSet runs after a mode is picked in Settings; set once at start.
	OnSet func()
	also  []func()
}

// AlsoOnSet adds f to what runs after a mode or the extras switch is
// picked in Settings; called at start only.
func (m *Modes) AlsoOnSet(f func()) { m.also = append(m.also, f) }

func (m *Modes) changed() {
	if m.OnSet != nil {
		m.OnSet()
	}
	for _, f := range m.also {
		f()
	}
}

// NewModes reads the Docker settings with getenv: EnvMode, else
// HOLYARRS_METADATA_URL=off (which means Your own keys).
func NewModes(getenv func(string) string) *Modes {
	m := &Modes{}
	if raw := strings.TrimSpace(getenv(EnvMode)); raw != "" {
		mode, ok := ParseMode(raw)
		m.env, m.envSet = mode, true
		if !ok {
			m.bad = raw
		} else if i := strings.Index(raw, "+"); i >= 0 && mode == ModeOwn {
			// "own+extras" is all of them; "own+streaming+wiki" just those.
			ids, bad := ParseExtras(raw[i+1:])
			if len(bad) > 0 {
				m.env, m.bad = ModeOff, raw
			} else {
				m.extras.Store(ids)
			}
		} else if mode == ModeOwn && strings.Contains(strings.ToLower(raw), "extras") {
			m.extras.Store(slices.Clone(ExtraIDs)) // "ownextras"
		}
	} else if strings.EqualFold(strings.TrimSpace(getenv(EnvServiceURL)), "off") {
		m.env, m.envSet = ModeOwn, true
	}
	m.cur.Store(ModeServer)
	return m
}

// EnvModes reads the Docker settings from the environment.
func EnvModes() *Modes { return NewModes(os.Getenv) }

// Current is the mode in force. A nil *Modes is the metadata server.
// Offline mode (HOLYARRS_OFFLINE) turns the metadata server off; Your own
// keys keeps working.
func (m *Modes) Current() Mode {
	v := m.chosen()
	if v == ModeServer && outbound.Offline() {
		return ModeOff
	}
	return v
}

// OffByOffline says offline mode is what turned the metadata server off.
func (m *Modes) OffByOffline() bool {
	return outbound.Offline() && m.chosen() == ModeServer
}

func (m *Modes) chosen() Mode {
	if m == nil {
		return ModeServer
	}
	if m.envSet {
		return m.env
	}
	if v, ok := m.cur.Load().(Mode); ok {
		return v
	}
	return ModeServer
}

// Locked says the Docker settings set the mode.
func (m *Modes) Locked() bool { return m != nil && m.envSet }

// BadValue is the Docker value that was not understood ("" when none).
func (m *Modes) BadValue() string {
	if m == nil {
		return ""
	}
	return m.bad
}

// Set applies the mode picked in Settings. It is refused while the Docker
// settings set it.
func (m *Modes) Set(v Mode) error {
	if m.Locked() {
		return ErrModeLocked
	}
	if _, ok := ParseMode(string(v)); !ok {
		return errors.New("mode must be full, own or off")
	}
	m.cur.Store(v)
	m.changed()
	return nil
}

// ExtraList is the extras ticked (in ExtraIDs order), whatever the mode.
func (m *Modes) ExtraList() []string {
	if m == nil {
		return nil
	}
	v, _ := m.extras.Load().([]string)
	return slices.Clone(v)
}

// ActiveExtras is the extras in force: those ticked while Your own keys is
// picked, else none.
func (m *Modes) ActiveExtras() []string {
	if m.Current() != ModeOwn || outbound.Offline() {
		return nil
	}
	return m.ExtraList()
}

// Extras says Your own keys is picked and at least one extra is ticked.
func (m *Modes) Extras() bool { return len(m.ActiveExtras()) > 0 }

// ExtraOn says Your own keys is picked and the extra id is ticked.
func (m *Modes) ExtraOn(id string) bool { return slices.Contains(m.ActiveExtras(), id) }

// SetExtras applies the extras ticked (unknown ids are dropped). It is
// refused while the Docker settings set the mode.
func (m *Modes) SetExtras(ids []string) error {
	if m.Locked() {
		return ErrModeLocked
	}
	clean, _ := ParseExtras(strings.Join(ids, ","))
	m.extras.Store(clean)
	m.changed()
	return nil
}

// Server says requests may go to the metadata server.
func (m *Modes) Server() bool { return m.Current() == ModeServer }

// Direct says this install may ask the outside sources itself (Your own keys).
func (m *Modes) Direct() bool { return m.Current() == ModeOwn }

// Guard wraps a client to an outside source: its requests go out only while
// allow says so for the current mode, and answer ErrSourceOff otherwise
// without being sent.
func (m *Modes) Guard(next http.RoundTripper, allow func(Mode) bool) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	return modeGuard{m: m, next: next, allow: allow}
}

// OwnOnly allows Your own keys only.
func OwnOnly(v Mode) bool { return v == ModeOwn }

// NotOff allows every mode but off.
func NotOff(v Mode) bool { return v != ModeOff }

type modeGuard struct {
	m     *Modes
	next  http.RoundTripper
	allow func(Mode) bool
}

func (g modeGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	if g.allow != nil && !g.allow(g.m.Current()) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, ErrSourceOff
	}
	return g.next.RoundTrip(req)
}

// unreached is the error for a request to the metadata server that did not
// get an answer: ErrSourceOff when the mode kept it in, ErrServiceSlow when
// it ran out of time, else ErrServiceUnavailable.
func unreached(err error) error {
	if errors.Is(err, ErrSourceOff) {
		return ErrSourceOff
	}
	if h := FakeIPHost(err); h != "" {
		return fakeIPDown{h}
	}
	var te interface{ Timeout() bool }
	if errors.As(err, &te) && te.Timeout() {
		return ErrServiceSlow
	}
	return ErrServiceUnavailable
}

// accessErr is the error for a credential that could not be read:
// ErrSourceOff when the mode kept the sign-up in, else ErrServiceAccess.
func accessErr(err error) error {
	if errors.Is(err, ErrSourceOff) {
		return ErrSourceOff
	}
	return ErrServiceAccess
}

// SourceOff says err comes from a lookup that is off on this install.
func SourceOff(err error) bool { return errors.Is(err, ErrSourceOff) }
