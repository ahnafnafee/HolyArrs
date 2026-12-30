package hooks

import (
	"crypto/rand"
	"regexp"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// streamLife is how long a media stream link works.
const streamLife = 10 * time.Minute

type stream struct {
	plugin, ref string // ref: a file id for media, a page id for pages
	until       time.Time
	// person is the only one a media link plays for; 0 is anyone signed in.
	// For a page it is who opened it, the only one who may renew it.
	person int64
	// viewer is who opened a page, read again for each of its files.
	viewer func() (webserver.Caller, bool)
}

// streams are the signed, short-lived media links handed to plugins. A link
// names a file by a random token, never by its path.
type streams struct {
	mu  sync.Mutex
	m   map[string]stream
	now func() time.Time
}

func newStreams() *streams { return &streams{m: map[string]stream{}, now: time.Now} }

func (s *streams) issue(plugin, ref string) (string, time.Time) {
	return s.add(stream{plugin: plugin, ref: ref})
}

func (s *streams) add(v stream) (string, time.Time) {
	tok := "hms_" + rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	return tok, s.put(tok, v)
}

// linkShape is what add makes; renew takes nothing else.
var linkShape = regexp.MustCompile(`^hms_[A-Z2-7]{26}$`)

// renew gives the link tok its full life again, for v. One that ended, or that
// a restart forgot, starts again: the caller has already checked that v's
// person may have it. A link in use stays with its own person and page.
func (s *streams) renew(tok string, v stream) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.m[tok]
	inUse := ok && !s.now().After(old.until)
	if !linkShape.MatchString(tok) || inUse && (old.person != v.person || old.plugin != v.plugin || old.ref != v.ref) {
		return time.Time{}, false
	}
	return s.put(tok, v), true
}

// put keeps v under tok for its full life and forgets every ended link. s.mu
// is held.
func (s *streams) put(tok string, v stream) time.Time {
	for k, old := range s.m {
		if s.now().After(old.until) {
			delete(s.m, k)
		}
	}
	v.until = s.now().Add(streamLife)
	s.m[tok] = v
	return v.until
}

// open is what a live token names.
func (s *streams) open(tok string) (stream, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[tok]
	if !ok || s.now().After(v.until) {
		delete(s.m, tok)
		return stream{}, false
	}
	return v, true
}

// drop ends every link of plugin.
func (s *streams) drop(plugin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		if v.plugin == plugin {
			delete(s.m, k)
		}
	}
}
