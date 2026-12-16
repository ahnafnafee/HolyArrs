package mediaservers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
)

// A plugin server is a media server a plugin serves, at plugin://<id>. It has
// no token: the plugin holds whatever its server needs. HolyArrs asks it for
// the same things it reads from the other kinds, and a plugin that is not
// running never costs the rows a working read left.

// ErrPluginDown says the plugin serving a media server is not running.
var ErrPluginDown = errors.New("plugin not running")

// ErrPluginAddress refuses a plugin server address that is not plugin://<id>.
var ErrPluginAddress = errors.New("a plugin media server's address is plugin:// and the plugin's id, like plugin://tofa")

// Provider is a media server a plugin serves. Every answer is already
// checked and clipped by the time it gets here.
type Provider interface {
	// Health is the server's name and version.
	Health(ctx context.Context) (string, error)
	Libraries(ctx context.Context) ([]Library, error)
	// Refresh asks the server to look at each folder again.
	Refresh(ctx context.Context, us []Update) error
	// People are the server's accounts, for the owner to link by hand.
	People(ctx context.Context) ([]PluginPerson, error)
	// WatchHistory is one page of what every account watched; cursor is
	// "" for the first page and Next of the page before after that.
	WatchHistory(ctx context.Context, cursor string) (WatchPage, error)
	// ItemLink is where a movie or show (kind) with one of ids (tmdb:603,
	// tvdb:100, imdb:tt1) opens on the server; "" when it lacks it.
	ItemLink(ctx context.Context, kind string, ids []string) (string, error)
}

// PluginPerson is one account on a plugin server.
type PluginPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// WatchPage is one page of a plugin server's watch history.
type WatchPage struct {
	Plays []WatchPlay
	// Next is the cursor of the next page; "" when this was the last.
	Next string
}

// WatchPlay is what one account watched of one movie or episode.
type WatchPlay struct {
	Account     string
	AccountName string
	// Kind is movie or episode; IDs are the movie's or the show's ids.
	Kind            string
	IDs             []string
	Season, Episode int
	Plays           int
	Last            *time.Time
}

// MaxWatchPages is the most watch history pages one pass reads from a
// plugin, so a plugin that keeps saying "more" cannot hold the pass.
const MaxWatchPages = 200

func isPlugin(m domain.MediaServer) bool { return m.Kind == "plugin" }

// linkKind is the kind people's links to m's accounts are kept under: one
// per plugin ("plugin:<id>"), since each plugin names its own accounts.
func linkKind(m domain.MediaServer) string {
	if isPlugin(m) {
		id, _ := downloads.PluginID(m.URL)
		return "plugin:" + id
	}
	return m.Kind
}

// pluginOf is the provider serving m.
func (l *Linker) pluginOf(m domain.MediaServer) (Provider, error) {
	id, ok := downloads.PluginID(m.URL)
	if !ok {
		return nil, ErrPluginAddress
	}
	if l.PluginServer == nil {
		return nil, ErrPluginDown
	}
	p := l.PluginServer(id)
	if p == nil {
		return nil, ErrPluginDown
	}
	return p, nil
}

func (l *Linker) pluginTest(ctx context.Context, m domain.MediaServer) (string, error) {
	p, err := l.pluginOf(m)
	if err != nil {
		return "", err
	}
	return p.Health(ctx)
}

func absInt(n int) int { return max(n, -n) }

func hasArtist(us []Update) bool {
	return slices.ContainsFunc(us, func(u Update) bool { return u.Kind == "artist" })
}

// pluginRunning says m's plugin answers now; a quick check, so a stopped
// plugin's server is not offered for linking.
func (l *Linker) pluginRunning(ctx context.Context, m domain.MediaServer) bool {
	p, err := l.pluginOf(m)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err = p.Health(ctx)
	return err == nil
}

func (l *Linker) pluginTell(ctx context.Context, m domain.MediaServer, us []Update) error {
	p, err := l.pluginOf(m)
	if err != nil {
		return err
	}
	if hasArtist(us) {
		// A server with no music library never hears of music; when its
		// libraries cannot be read, everything is sent as before.
		if libs, err := p.Libraries(ctx); err == nil && !slices.ContainsFunc(libs, func(x Library) bool { return x.Kind == "music" }) {
			us = slices.DeleteFunc(slices.Clone(us), func(u Update) bool { return u.Kind == "artist" })
			if len(us) == 0 {
				return nil
			}
		}
	}
	return p.Refresh(ctx, us)
}

func (l *Linker) pluginLibraries(ctx context.Context, m domain.MediaServer) ([]Library, error) {
	p, err := l.pluginOf(m)
	if err != nil {
		return nil, err
	}
	return p.Libraries(ctx)
}

func (l *Linker) pluginPeople(ctx context.Context, m domain.MediaServer) ([]PluginPerson, error) {
	p, err := l.pluginOf(m)
	if err != nil {
		return nil, err
	}
	return p.People(ctx)
}

func (l *Linker) pluginItemLink(ctx context.Context, m domain.MediaServer, kind string, ids []string) (string, error) {
	p, err := l.pluginOf(m)
	if err != nil {
		return "", err
	}
	return p.ItemLink(ctx, kind, ids)
}

// pluginWatchPass reads every page of a plugin server's watch history.
func (l *Linker) pluginWatchPass(ctx context.Context, m domain.MediaServer, keys map[string]int64) (*watchPass, error) {
	p, err := l.pluginOf(m)
	if err != nil {
		return nil, err
	}
	pass := newWatchPass()
	cursor := ""
	for page := 0; ; page++ {
		if page >= MaxWatchPages {
			return nil, errors.New("the plugin gave too many watch history pages")
		}
		wp, err := p.WatchHistory(ctx, cursor)
		if err != nil {
			return nil, err
		}
		for _, w := range wp.Plays {
			kind := "movie"
			if w.Kind == "episode" {
				kind = "show"
			}
			var title int64
			for _, id := range w.IDs {
				if title = keys[kind+"|"+id]; title != 0 {
					break
				}
			}
			if title == 0 || w.Account == "" || (w.Kind == "episode" && w.Episode < 1) {
				continue
			}
			if w.AccountName != "" {
				pass.names[w.Account] = w.AccountName
			}
			if w.Kind == "episode" {
				pass.add(w.Account, title, w.Season, w.Episode, w.Plays, w.Last)
			} else {
				pass.add(w.Account, title, 0, 0, w.Plays, w.Last)
			}
		}
		if wp.Next == "" || wp.Next == cursor {
			return pass, nil
		}
		cursor = wp.Next
	}
}

// readPluginWatch reads one plugin server's watch history and keeps it,
// unless the pass looks broken: no rows, or under half the rows the last
// pass kept. A plugin that broke must not wipe the history it gave before,
// so the old rows stay and the server says why. A real drop (history
// cleared on the server) gives the same small pass again, so a second
// pass within a tenth of the refused one is kept. An empty pass is never
// kept: a plugin whose sign-in ran out answers an empty list every time.
func (l *Linker) readPluginWatch(ctx context.Context, m domain.MediaServer, keys map[string]int64) error {
	p, err := l.pluginWatchPass(ctx, m, keys)
	if errors.Is(err, ErrPluginDown) {
		markError(ctx, l.Store, m.ID, ErrPluginDown.Error())
		return nil
	}
	if err != nil {
		return err
	}
	rows := p.list()
	had, err := watchRowCount(ctx, l.Store.Read(), m.ID)
	if err != nil {
		return err
	}
	n := len(rows)
	if had > 0 && (n == 0 || n < (had+1)/2) {
		if prev, ok := l.refusedWatch.Load(m.ID); ok && n > 0 && 10*absInt(n-prev.(int)) <= prev.(int) {
			l.refusedWatch.Delete(m.ID)
			log.Printf("media servers: %s: two passes agree on %d watch history rows, down from %d; kept", m.Name, n, had)
			return replaceWatchState(ctx, l.Store, m.ID, rows, time.Now().UTC())
		}
		l.refusedWatch.Store(m.ID, n)
		msg := fmt.Sprintf("the plugin gave %d watch history rows, down from %d; the old ones are kept", len(rows), had)
		if !strings.HasPrefix(m.LastError, "the plugin gave ") {
			log.Printf("media servers: %s: %s", m.Name, msg)
		}
		markError(ctx, l.Store, m.ID, msg)
		return nil
	}
	l.refusedWatch.Delete(m.ID)
	return replaceWatchState(ctx, l.Store, m.ID, rows, time.Now().UTC())
}
