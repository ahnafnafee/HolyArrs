package metadata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// errTVDBServerOff is the metadata server saying it has no TVDB key
// (source_disabled), or a mode that keeps the server out: TMDB answers.
var errTVDBServerOff = errors.New("the metadata server does not serve TheTVDB")

// HostedTVDB reads TheTVDB through the metadata server, which holds the key,
// so a show can follow TVDB's numbers (the ones Sonarr names files by) with no
// key of the owner's own. Only TVDB ids are looked up; any other id kind
// answers errTVDBServerOff so TMDB takes it.
type HostedTVDB struct{ Service *Service }

// TVDB answers its own shows only: other ids go to TMDB.
func (h HostedTVDB) Show(ctx context.Context, id string) (Show, error) {
	kind, v, ok := splitID(id)
	if !ok || kind != "tvdb" {
		return Show{}, errTVDBServerOff
	}
	if n, err := strconv.ParseInt(v, 10, 64); err != nil || n <= 0 {
		return Show{}, ErrShowNotFound
	}
	var sh hostedTVDBShow
	if err := h.get(ctx, "/metadata/v1/shows/tvdb/"+v, nil, &sh); err != nil {
		return Show{}, err
	}
	if strconv.FormatInt(sh.ID, 10) != v {
		return Show{}, ErrServiceInvalid
	}
	eps, err := h.episodes(ctx, v)
	if err != nil {
		return Show{}, err
	}
	if len(eps.Episodes) > serviceMaxEpisodes {
		// A cut-short list would make a refresh delete real episodes.
		return Show{}, ErrServiceInvalid
	}
	out, err := sh.show()
	if err != nil {
		return Show{}, err
	}
	seen := map[[2]int]bool{}
	for _, e := range eps.Episodes {
		// An odd entry (bad numbers, a repeat, unreadable name) is left out
		// rather than failing the whole show.
		name, err := serviceTitleText(e.Name, false)
		if err != nil || e.Season < 0 || e.Episode < 0 || e.ID <= 0 || e.Absolute < 0 || seen[[2]int{e.Season, e.Episode}] {
			continue
		}
		seen[[2]int{e.Season, e.Episode}] = true
		ep := Episode{Season: e.Season, Number: e.Episode, Absolute: e.Absolute, Name: name, ID: strconv.FormatInt(e.ID, 10)}
		if e.Season == 0 {
			ep.Absolute = 0
		}
		if e.AirDate != "" {
			ep.AirDate, ep.AirDay = dayStart(e.AirDate)
		}
		out.Episodes = append(out.Episodes, ep)
	}
	out.finish()
	return out, nil
}

// hostedTVDBEpisodes is one show's episodes as the server gives them.
type hostedTVDBEpisodes struct {
	Status   string `json:"status"`
	Episodes []struct {
		ID       int64  `json:"tvdb_id"`
		Season   int    `json:"season"`
		Episode  int    `json:"episode"`
		Absolute int    `json:"absolute"`
		AirDate  string `json:"air_date"`
		Name     string `json:"name"`
	} `json:"episodes"`
}

func (h HostedTVDB) episodes(ctx context.Context, v string) (eps hostedTVDBEpisodes, err error) {
	err = h.get(ctx, "/metadata/v1/shows/tvdb/"+v+"/episodes", nil, &eps)
	return eps, err
}

// ShowSummary takes "tvdb:<id>" and returns the show's status and season
// numbers in one request, for a show a search already named.
func (h HostedTVDB) ShowSummary(ctx context.Context, id string) (Show, error) {
	kind, v, ok := splitID(id)
	if !ok || kind != "tvdb" {
		return Show{}, errTVDBServerOff
	}
	if n, err := strconv.ParseInt(v, 10, 64); err != nil || n <= 0 {
		return Show{}, ErrShowNotFound
	}
	eps, err := h.episodes(ctx, v)
	if err != nil {
		return Show{}, err
	}
	out := Show{Source: "tvdb", IDs: map[string]string{"tvdb": v}}
	if eps.Status != "" {
		out.Status = tvdbStatus(eps.Status)
	}
	seen := map[int]bool{}
	for _, e := range eps.Episodes {
		if e.Season >= 0 && !seen[e.Season] {
			seen[e.Season] = true
			out.Seasons = append(out.Seasons, Season{Number: e.Season})
		}
	}
	return out, nil
}

// SearchShows finds shows by name on TVDB through the server.
func (h HostedTVDB) SearchShows(ctx context.Context, query string) ([]Show, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []Show{}, nil
	}
	if r := []rune(query); len(r) > 100 {
		query = string(r[:100])
	}
	var res struct {
		Results []hostedTVDBShow `json:"results"`
	}
	if err := h.get(ctx, "/metadata/v1/shows/tvdb/search", url.Values{"q": {query}}, &res); err != nil {
		if errors.Is(err, ErrShowNotFound) {
			return []Show{}, nil
		}
		return nil, err
	}
	out := make([]Show, 0, len(res.Results))
	for _, r := range res.Results {
		// A result that fails the checks is left out; the rest still count.
		if sh, err := r.show(); r.ID > 0 && err == nil {
			out = append(out, sh)
		}
	}
	return out, nil
}

// reSpamName is a TVDB alias that is an advert (a web address), not a name.
var reSpamName = regexp.MustCompile(`(?i)https?:|www\.|\.(?:com|net|org|io|tv|to|cc|me|xyz|site|online|info)\b`)

// hostedTVDBShow is one show as the server gives it.
type hostedTVDBShow struct {
	ID         int64    `json:"tvdb_id"`
	Name       string   `json:"name"`
	NameEn     string   `json:"name_en"`
	Aliases    []string `json:"aliases"`
	Year       string   `json:"year"`
	FirstAired string   `json:"first_aired"`
	Status     string   `json:"status"`
	Poster     string   `json:"poster"`
	IMDb       string   `json:"imdb_id"`
	TMDB       int64    `json:"tmdb_id"`
	Overview   string   `json:"overview"`
	Language   string   `json:"original_language"`
	Network    string   `json:"network"`
	Runtime    int      `json:"runtime"`
}

// show maps the server's answer as TVDB with a key of one's own does: the
// English name names the show, the original one becomes another name.
// Text is checked as the other server sources check it; a poster that is
// not an https address is dropped.
func (r hostedTVDBShow) show() (Show, error) {
	var err error
	for _, f := range []*string{&r.Name, &r.NameEn, &r.Language, &r.Network, &r.Year, &r.FirstAired, &r.Status, &r.IMDb} {
		if *f, err = serviceTitleText(*f, false); err != nil {
			return Show{}, err
		}
	}
	if r.Overview, err = serviceTitleText(r.Overview, true); err != nil {
		return Show{}, err
	}
	if r.Name == "" && r.NameEn == "" || r.ID <= 0 || r.Runtime < 0 {
		return Show{}, ErrServiceInvalid
	}
	if r.Name == "" {
		r.Name = r.NameEn
	}
	if !servicePictureURL(r.Poster) {
		r.Poster = ""
	}
	out := Show{Source: "tvdb", Name: r.Name, Year: yearOf(r.Year), Status: tvdbStatus(r.Status), Poster: r.Poster,
		Overview: r.Overview, OriginalLanguage: lang(r.Language), Network: r.Network, Runtime: r.Runtime,
		IDs: map[string]string{"tvdb": strconv.FormatInt(r.ID, 10)}}
	if out.Year == 0 {
		out.Year = yearOf(r.FirstAired)
	}
	if strings.HasPrefix(r.IMDb, "tt") && serviceExternalID(r.IMDb) {
		out.IDs["imdb"] = r.IMDb
	}
	if r.TMDB > 0 {
		out.IDs["tmdb"] = strconv.FormatInt(r.TMDB, 10)
	}
	more := r.Aliases
	if en := strings.TrimSpace(r.NameEn); en != "" && !strings.EqualFold(en, out.Name) {
		more = append([]string{out.Name}, more...)
		out.Name = en
	}
	seen := map[string]bool{strings.ToLower(out.Name): true}
	for _, n := range more {
		if n, err = serviceTitleText(n, false); err != nil {
			continue
		}
		if n != "" && !seen[strings.ToLower(n)] && !reSpamName.MatchString(n) {
			seen[strings.ToLower(n)] = true
			out.OtherNames = append(out.OtherNames, n)
		}
	}
	return out, nil
}

// get reads one server answer into out. 404 source_disabled (no key on the
// server) and a mode that keeps the server out are errTVDBServerOff; any
// other 404 is ErrShowNotFound; 202 is the server's pending wait.
func (h HostedTVDB) get(ctx context.Context, path string, q url.Values, out any) error {
	if h.Service == nil {
		return errTVDBServerOff
	}
	s := h.Service
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	tok, err := s.access(ctx)
	if err != nil || tok == "" || strings.ContainsAny(tok, "\r\n") {
		if errors.Is(accessErr(err), ErrSourceOff) {
			return errTVDBServerOff
		}
		return accessErr(err)
	}
	u := s.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	resp, err := s.doPending(ctx, req)
	if err != nil {
		if e := unreached(err); errors.Is(e, ErrSourceOff) {
			return errTVDBServerOff
		} else {
			return e
		}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusAccepted:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		return pendingFrom(b)
	case resp.StatusCode == http.StatusNotFound:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		var e struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Code == "source_disabled" {
			return errTVDBServerOff
		}
		return ErrShowNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		s.hold.set(resp.Header.Get("Retry-After"), nil, time.Now())
		return ErrServiceBusy
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrServiceAccess
	case resp.StatusCode == http.StatusBadRequest:
		// An older server without these routes.
		return errTVDBServerOff
	case resp.StatusCode != http.StatusOK:
		return ErrServiceUnavailable
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return ErrServiceUnavailable
	}
	if json.NewDecoder(bytes.NewReader(b)).Decode(out) != nil {
		return ErrServiceInvalid
	}
	return nil
}
