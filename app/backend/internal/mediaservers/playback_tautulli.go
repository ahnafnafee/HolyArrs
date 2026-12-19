package mediaservers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// The history is brought over a page at a time: the browser asks for the next
// one, so nothing runs on after the owner leaves and the key is never saved.
const tautulliPageSize = 100

// tautulliLookups is how many Plex lookups one page runs at once.
const tautulliLookups = 4

// An imported play is known by Tautulli's row, so a second import adds nothing.
const tautulliSession = "tautulli:"

// A play HolyArrs recorded itself this close to a Tautulli one is the same play.
const tautulliOverlap = 10 * time.Minute

// A recorded play that started this long before a Tautulli one is never the same play.
const tautulliLongest = 24 * time.Hour

var (
	errTautulli    = errors.New("Tautulli did not answer. Check the address and the API key")
	errTautulliURL = errors.New("the Tautulli address must be an http or https link, like http://192.168.1.10:8181")
)

// loose reads a value Tautulli sends as a number, a string or nothing.
type loose string

func (v *loose) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*v = ""
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) != nil {
		s = string(b)
	}
	*v = loose(strings.TrimSpace(s))
	return nil
}

func (v loose) int() int64 {
	n, _ := strconv.ParseFloat(string(v), 64)
	if n < 0 || n > 1e15 {
		return 0
	}
	return int64(n)
}

type tautulliRow struct {
	Row          loose `json:"row_id"`
	Date         loose `json:"date"`
	Started      loose `json:"started"`
	Stopped      loose `json:"stopped"`
	PlayDuration loose `json:"play_duration"`
	Duration     loose `json:"duration"`
	UserID       loose `json:"user_id"`
	User         loose `json:"user"`
	FriendlyName loose `json:"friendly_name"`
	Player       loose `json:"player"`
	MediaType    loose `json:"media_type"`
	Key          loose `json:"rating_key"`
	ShowKey      loose `json:"grandparent_rating_key"`
	Title        loose `json:"title"`
	Show         loose `json:"grandparent_title"`
	Decision     loose `json:"transcode_decision"`
	Live         loose `json:"live"`
}

// tautulliHistory reads one page, oldest first: plays added while the import
// runs go to the end and move nothing already read.
func tautulliHistory(ctx context.Context, address, key string, start int) ([]tautulliRow, int, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	if checkURL(address) != nil {
		return nil, 0, errTautulliURL
	}
	query := url.Values{
		"apikey": {strings.TrimSpace(key)}, "cmd": {"get_history"}, "grouping": {"0"}, "include_activity": {"0"},
		"order_column": {"date"}, "order_dir": {"asc"}, "start": {strconv.Itoa(start)}, "length": {strconv.Itoa(tautulliPageSize)},
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/api/v2?"+query.Encode(), nil) // External API path
	if err != nil {
		return nil, 0, errTautulliURL
	}
	// Tautulli usually sits on the home network. A redirect would carry the key
	// somewhere else, so none is followed.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = outbound.PolicyDialer(outbound.NotMetadata).DialContext
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, errTautulli // the cause would name the address, key and all
	}
	defer resp.Body.Close()
	var answer struct {
		Response struct {
			Result string `json:"result"`
			Data   struct {
				Total int           `json:"recordsFiltered"`
				Rows  []tautulliRow `json:"data"`
			} `json:"data"`
		} `json:"response"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer) != nil || answer.Response.Result != "success" {
		return nil, 0, errTautulli
	}
	return answer.Response.Data.Rows, answer.Response.Data.Total, nil
}

// plexAccounts maps a name to the account number Plex's own sessions report,
// which is not Tautulli's for the server's owner.
func (l *Linker) plexAccounts(ctx context.Context, m domain.MediaServer) (map[string]playbackPerson, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/accounts", nil) // External API path
	if err != nil {
		return nil, err
	}
	var mc struct {
		Accounts []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"name,attr"`
		} `xml:"Account"`
	}
	if outbound.UnmarshalXML(b, &mc) != nil {
		return nil, errors.New("the server's answer was not a Plex accounts list")
	}
	out := map[string]playbackPerson{}
	for _, a := range mc.Accounts {
		if a.Name != "" {
			out[strings.ToLower(a.Name)] = playbackPerson{Account: a.ID, Name: a.Name}
		}
	}
	return out, nil
}

type plexItemFacts struct {
	guids   []string
	library string
}

// plexFacts reads a movie's or show's outside ids and library. An item that
// left Plex has neither; its plays are still kept under their title. A server
// that did not answer is an error: a play saved unlinked is not read again.
func (l *Linker) plexFacts(ctx context.Context, m domain.MediaServer, key string) (plexItemFacts, error) {
	b, err := l.do(ctx, m, http.MethodGet, "/library/metadata/"+url.PathEscape(key)+"?includeGuids=1", nil) // External API path
	if err != nil {
		var silent noAnswer
		if errors.As(err, &silent) {
			return plexItemFacts{}, err
		}
		return plexItemFacts{}, nil
	}
	type item struct {
		Guids []struct {
			ID string `xml:"id,attr"`
		} `xml:"Guid"`
	}
	var mc struct {
		Library string `xml:"librarySectionTitle,attr"`
		Videos  []item `xml:"Video"`
		Shows   []item `xml:"Directory"`
	}
	if outbound.UnmarshalXML(b, &mc) != nil {
		return plexItemFacts{}, nil
	}
	out := plexItemFacts{library: playbackText(mc.Library, 160)}
	for _, found := range append(mc.Videos, mc.Shows...) {
		out.guids = append(out.guids, guidIDs(found.Guids)...)
	}
	return out, nil
}

type importedPlay struct {
	session, account, item, title, person, device, method, library, kind, factsKey string
	started, stopped                                                               time.Time
	watched                                                                        int64
	guids                                                                          []string
	// libraryOnly: the show is unknown, so the episode itself gives the library and no ids.
	libraryOnly bool
}

// tautulliPlays keeps the finished movie and episode plays of a page.
func tautulliPlays(rows []tautulliRow, accounts map[string]playbackPerson, now time.Time) []importedPlay {
	// A play dated in the future is a broken row; it would sort as the newest for good.
	latest := now.Add(24 * time.Hour).Unix()
	var out []importedPlay
	for _, r := range rows {
		started := r.Started.int()
		if started == 0 {
			started = r.Date.int()
		}
		kind := string(r.MediaType)
		if (kind != "movie" && kind != "episode") || r.Live.int() == 1 || r.Row.int() == 0 || r.UserID == "" || r.Key == "" ||
			len(r.UserID) > 160 || len(r.Key) > 160 || started == 0 || r.Stopped.int() < started || r.Stopped.int() > latest {
			continue
		}
		watched := r.PlayDuration.int()
		if watched == 0 {
			watched = r.Duration.int()
		}
		p := importedPlay{
			session: tautulliSession + strconv.FormatInt(r.Row.int(), 10), account: string(r.UserID), item: string(r.Key),
			title: string(r.Title), person: string(r.FriendlyName), device: string(r.Player), method: "unknown",
			kind: "movie", factsKey: string(r.Key),
			started: time.Unix(started, 0), stopped: time.Unix(r.Stopped.int(), 0),
			watched: min(watched, r.Stopped.int()-started) * 1000,
		}
		if p.person == "" {
			p.person = string(r.User)
		}
		// Only the Plex user name: a display name can be anyone's.
		if account, ok := accounts[strings.ToLower(string(r.User))]; ok {
			p.account, p.person = account.Account, account.Name
		}
		switch strings.ToLower(string(r.Decision)) {
		case "direct play":
			p.method = "direct_play"
		case "copy":
			p.method = "direct_stream"
		case "transcode":
			p.method = "transcode"
		}
		if kind == "episode" {
			p.kind, p.factsKey = "show", string(r.ShowKey)
			if p.factsKey == "" {
				p.factsKey, p.libraryOnly = p.item, true
			}
			if r.Show != "" {
				p.title = string(r.Show) + " · " + p.title
			}
		}
		out = append(out, p)
	}
	return out
}

type tautulliResult struct {
	// Next is where the following page starts; Done says there is none.
	Next  int  `json:"next"`
	Total int  `json:"total"`
	Added int  `json:"added"`
	Done  bool `json:"done"`
}

func (l *Linker) importTautulli(ctx context.Context, m domain.MediaServer, address, key string, start int) (tautulliResult, error) {
	rows, total, err := tautulliHistory(ctx, address, key, start)
	if err != nil {
		return tautulliResult{}, err
	}
	accounts, err := l.plexAccounts(ctx, m)
	if err != nil {
		return tautulliResult{}, err
	}
	plays := tautulliPlays(rows, accounts, time.Now())
	facts := map[string]plexItemFacts{}
	var items []string
	for _, p := range plays {
		if _, seen := facts[p.factsKey]; p.factsKey != "" && !seen {
			facts[p.factsKey] = plexItemFacts{}
			items = append(items, p.factsKey)
		}
	}
	// A few at once: a page names up to 100 titles, and Plex answers each in its own request.
	var mu sync.Mutex
	var failed error
	sem := make(chan struct{}, tautulliLookups)
	var wg sync.WaitGroup
	for _, item := range items {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			found, err := l.plexFacts(ctx, m, item)
			mu.Lock()
			defer mu.Unlock()
			facts[item] = found
			failed = cmp.Or(failed, err)
		})
	}
	wg.Wait()
	if failed != nil {
		return tautulliResult{}, failed
	}
	for i := range plays {
		found := facts[plays[i].factsKey]
		plays[i].library = found.library
		if !plays[i].libraryOnly {
			plays[i].guids = found.guids
		}
	}
	if err := ctx.Err(); err != nil {
		return tautulliResult{}, err // never save a page half looked up
	}
	added, err := saveImportedPlays(ctx, l.Store, m.ID, plays)
	next := start + len(rows)
	return tautulliResult{Next: next, Total: total, Added: added, Done: len(rows) == 0 || next >= total}, err
}

// importPlayback brings one page of a Tautulli history into a Plex server.
func (h *Handlers) importPlayback(w http.ResponseWriter, r *http.Request) {
	m, ok := h.playbackServer(w, r)
	if !ok {
		return
	}
	if m.Kind != "plex" {
		webserver.Fail(w, http.StatusBadRequest, "Tautulli keeps Plex history only")
		return
	}
	var in struct {
		URL   string `json:"url"`
		Key   string `json:"api_key"`
		Start int    `json:"start"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.URL == "" || in.Key == "" || in.Start < 0 {
		webserver.Fail(w, http.StatusBadRequest, "send the Tautulli url and api_key")
		return
	}
	out, err := h.Linker.importTautulli(r.Context(), m, in.URL, in.Key, in.Start)
	// The two Tautulli lines are written out so they are translated.
	switch {
	case errors.Is(err, errTautulli):
		webserver.Fail(w, http.StatusBadGateway, "Tautulli did not answer. Check the address and the API key")
	case errors.Is(err, errTautulliURL):
		webserver.Fail(w, http.StatusBadRequest, "the Tautulli address must be an http or https link, like http://192.168.1.10:8181")
	case err != nil:
		webserver.Fail(w, http.StatusBadGateway, err.Error())
	default:
		webserver.WriteJSON(w, http.StatusOK, out)
	}
}
