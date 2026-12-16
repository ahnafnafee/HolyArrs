package sources

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources/cards/readers"
)

// Sites read through a site card: the card says how to ask and where each
// value sits, and the calls go out under the Source's own network rules.

// cardSite is the add form's entry for a carded site.
func cardSite(id string) Site {
	c := cards.Current()[id]
	if c == nil {
		return Site{}
	}
	return Site{ID: c.ID, Name: c.Name, URL: c.Addresses[0], Private: c.Private, Kinds: c.Kinds,
		GapMS: c.Pacing.GapMS, PerHour: c.Pacing.PerHour, TimeoutMS: c.Pacing.TimeoutMS}
}

// queryKinds are the card kinds a call is for: the one a search wants, or
// for the newest list those the Source's categories name (all when none).
func queryKinds(card *cards.Card, q Query) []string {
	if !q.feed {
		kind := "movie"
		switch {
		case q.Music:
			kind = "music"
		case q.TV:
			kind = "tv"
		}
		if !slices.Contains(card.Kinds, kind) {
			return nil
		}
		return []string{kind}
	}
	var out []string
	for _, n := range q.Categories {
		kind := map[int]string{2: "movie", 3: "music", 5: "tv"}[n/1000]
		if slices.Contains(card.Kinds, kind) && !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	if len(out) == 0 {
		return card.Kinds
	}
	return out
}

// cardText is what the site is searched with; "" reads its newest list.
func cardText(card *cards.Card, q Query) string {
	if q.feed {
		return ""
	}
	switch card.SearchText {
	case "title":
		return textQuery(Query{Title: q.Title})
	case "episode_number":
		return nyaaText(q)
	case "imdb":
		if id := fullIMDb(q.IMDb); id != "" {
			return id
		}
		return textQuery(Query{Title: q.Title})
	}
	return siteText(q)
}

// cardRequest builds the call for q; ok is false when the site has nothing
// to ask for it.
func cardRequest(card *cards.Card, base string, q Query, secret string) (b cards.Built, ok bool, err error) {
	kinds := queryKinds(card, q)
	if len(kinds) == 0 {
		return b, false, nil
	}
	text := cardText(card, q)
	// These sites are asked by name alone, so with no name there is no search.
	if !q.feed && text == "" && (card.SearchText == "episode_number" || card.SearchText == "imdb") {
		return b, false, ErrNothingToSearch
	}
	r := &card.Search
	if text == "" {
		if r = card.Latest; r == nil {
			return b, false, nil
		}
	}
	// A site searched only by IMDb id has nothing to ask without one.
	if !q.feed && q.IMDb == "" && !strings.Contains(r.Path+string(r.Body), "{text}") {
		return b, false, nil
	}
	cq := cards.Query{Text: text, IMDb: q.IMDb, Kinds: kinds}
	switch card.SignIn.Type {
	case "key":
		cq.Key = strings.TrimSpace(secret)
	case "cookie":
		cq.Cookie = iptCookie(secret)
	}
	b, err = card.Build(r, base, cq)
	return b, err == nil, err
}

// cardCookieGone is what the person sees when a cookie site no longer takes the cookie.
func cardCookieGone(card *cards.Card) string {
	return card.Name + " no longer takes the cookie; copy a fresh one"
}

func (c *Client) cardSearch(ctx context.Context, card *cards.Card, base string, q Query) ([]Item, error) {
	cookieSite := card.SignIn.Type == "cookie"
	if cookieSite && iptCookie(c.cfg.APIKey) == "" {
		return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " needs your browser cookie"}
	}
	b, ok, err := cardRequest(card, base, q, c.cfg.APIKey)
	if !ok {
		return nil, err
	}
	head := http.Header{}
	for k, v := range b.Headers {
		head.Set(k, v)
	}
	if agent := strings.TrimSpace(c.cfg.SiteAgent); cookieSite && agent != "" {
		// A cookie made behind a bot check only works with the browser that made it.
		head.Set("User-Agent", agent)
	}
	raw, err := c.send(ctx, b.Method, b.URL, b.Body, head)
	var se *Error
	if cookieSite && errors.As(err, &se) && se.Kind == KindLoginRefused {
		return nil, &Error{Kind: KindLoginRefused, Msg: cardCookieGone(card)}
	}
	if err != nil {
		return nil, err
	}
	items, err := parseCard(card, base, raw)
	if cookieSite && errors.As(err, &se) && se.Kind == KindLoginRefused {
		return nil, &Error{Kind: KindLoginRefused, Msg: cardCookieGone(card)}
	}
	if err != nil {
		return nil, err
	}
	if id := fullIMDb(q.IMDb); card.SearchText == "imdb" && !q.feed && id != "" {
		// Do not accept an unrelated newest list if the site ignores the id.
		items = slices.DeleteFunc(items, func(it Item) bool { return it.IMDb != readers.IMDb(id) })
	}
	if card.SearchText == "episode_number" && !q.feed {
		c.keepAnswer(b.URL, items)
	}
	return items, nil
}

// parseCard reads a site's answer with its card; base is the Source's address.
func parseCard(card *cards.Card, base string, raw []byte) ([]Item, error) {
	r, err := readers.Compile(card.Reader, base)
	if err != nil {
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " has a site card HolyArrs cannot use"}
	}
	got, err := r.Read(raw)
	switch {
	case errors.Is(err, readers.ErrBlocked):
		return nil, &Error{Kind: KindBlocked, Msg: card.Name + " showed a bot check or a block page"}
	case errors.Is(err, readers.ErrSignedOut):
		return nil, &Error{Kind: KindLoginRefused, Msg: card.Name + " asks to sign in again"}
	case err != nil:
		return nil, &Error{Kind: KindBroken, Msg: card.Name + " answered with something that is not its result list"}
	}
	out := make([]Item, 0, len(got))
	for _, g := range got {
		it := Item{Title: g.Title, Link: g.Link, InfoHash: g.InfoHash, InfoURL: webLink(g.InfoURL), Size: g.Size,
			Published: g.Published, IMDb: g.IMDb, Protocol: "torrent", Languages: addLanguages(nil, g.Language)}
		it.GUID = g.ID
		if h := strings.ToLower(g.ID); releasename.ValidInfoHash(h) {
			it.GUID = h
		}
		for _, next := range []string{g.InfoURL, g.InfoHash, g.Link} {
			if it.GUID == "" {
				it.GUID = next
			}
		}
		if g.Seeders != nil {
			leechers := 0
			if g.Leechers != nil {
				leechers = *g.Leechers
			}
			it.Seeders, it.Peers = intPtr(*g.Seeders), intPtr(*g.Seeders+leechers)
		}
		out = append(out, it)
	}
	return out, nil
}

// fullIMDb restores IMDb's prefix and leading zeros from HolyArrs' numeric ids.
func fullIMDb(id string) string {
	id = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "tt")
	if len(id) > 12 {
		return ""
	}
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || n == 0 {
		return ""
	}
	s := strconv.FormatUint(n, 10)
	return "tt" + strings.Repeat("0", max(0, 7-len(s))) + s
}
