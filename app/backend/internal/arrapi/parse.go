package arrapi

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// videoExt is the file extension a release name may carry when it is
// really a file name; the old apps leave it out of releaseTitle.
var videoExt = regexp.MustCompile(`(?i)\.(mkv|mp4|m4v|avi|mov|wmv|ts|m2ts|iso|torrent|nzb)$`)

// A release name may carry ids: "tt0463985" or "{imdb-tt0463985}",
// "{tmdb-9615}" or "tmdbid-9615", "{tvdb-81797}".
var (
	nameIMDb = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(tt\d{7,9})(?:$|[^0-9])`)
	nameTMDb = regexp.MustCompile(`(?i)tmdb(?:id)?[-=: ]?(\d+)`)
	nameTVDb = regexp.MustCompile(`(?i)tvdb(?:id)?[-=: ]?(\d+)`)
)

// repackTag tells a REPACK or RERIP from a PROPER; both raise the revision.
var repackTag = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:repack|rerip)\d?(?:$|[^a-z0-9])`)

// bracketHash is the CRC a fansub name ends with: "... [EEE88720]".
var bracketHash = regexp.MustCompile(`\[([0-9A-Fa-f]{8})\]$`)

func releaseHash(release string) string {
	if m := bracketHash.FindStringSubmatch(strings.TrimSpace(release)); m != nil {
		return m[1]
	}
	return ""
}

// parsedLanguages are the languages a name says, as this side numbers
// them; "Unknown" when it says none.
func parsedLanguages(side string, p releasename.Result) []language {
	if l := languagesOf(side, p.Languages); len(l) > 0 {
		return l
	}
	return []language{{ID: 0, Name: "Unknown"}}
}

// parseRow is what matching a name needs of a Title. Callers may ask once
// per torrent, so the rest of a large Library's columns stay unread.
type parseRow struct {
	ID               int64             `db:"id"`
	Kind             string            `db:"kind"`
	Name             string            `db:"name"`
	ProviderName     string            `db:"provider_name"`
	CustomName       *string           `db:"custom_name"`
	Year             *int              `db:"year"`
	OriginalLanguage *string           `db:"original_language"`
	Aliases          []string          `db:"aliases,json"`
	SourceIDs        map[string]string `db:"source_ids,json"`
}

// parseRefs lists the Library titles of this side's kind a name can be
// matched with, one small record each, as a feed is matched.
func (h *handler) parseRefs(r *http.Request) ([]mediafiles.TitleRef, []parseRow, error) {
	kind := "movie"
	if h.side == "sonarr" {
		kind = "show"
	}
	rows, err := database.Select[parseRow](r.Context(), h.Store.Read(), "titles", "kind = ? AND state NOT IN ('removed', 'lookup_failed')", kind)
	if err != nil {
		return nil, nil, err
	}
	refs := make([]mediafiles.TitleRef, 0, len(rows))
	for _, x := range rows {
		t := mediafiles.Title{Name: x.Name, ProviderName: x.ProviderName, CustomName: x.CustomName, Aliases: x.Aliases}
		ref := mediafiles.TitleRef{ID: x.ID, Kind: x.Kind, Name: t.SearchName(), Aliases: t.SearchAliases()}
		if x.Year != nil {
			ref.Year = *x.Year
		}
		if x.OriginalLanguage != nil {
			ref.OriginalLanguage = *x.OriginalLanguage
		}
		refs = append(refs, ref)
	}
	return refs, rows, nil
}

// parseTitle is GET /parse?title=: it reads a release name and says which
// Library title it names. Qui and cross-seed ask this to turn a torrent
// name into tvdb, tmdb and imdb ids. A name nothing in the Library matches
// still answers 200, without a series or movie, as the old apps do.
func (h *handler) parseTitle(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(query(r, "title"))
	if name == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	refs, titles, err := h.parseRefs(r)
	if err != nil {
		internalError(w, err)
		return
	}
	out := map[string]any{"title": name, "customFormatScore": 0, "languages": []language{{ID: 0, Name: "Unknown"}}, "customFormats": []any{}}
	if h.side == "sonarr" {
		out["episodes"] = []episode{}
	}
	if h.side == "radarr" {
		err = h.parseMovie(r, name, refs, titles, out)
	} else {
		err = h.parseShow(r, name, refs, titles, out)
	}
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// nameIDs are the ids a release name carries that a title of this side can
// be told by. An imdb id in a show's name may be the episode's.
func nameIDs(side, name string) map[string]string {
	ids := map[string]string{}
	read := func(key string, re *regexp.Regexp) {
		if m := re.FindStringSubmatch(name); m != nil {
			ids[key] = strings.ToLower(m[1])
		}
	}
	read("tmdb", nameTMDb)
	if side == "sonarr" {
		read("tvdb", nameTVDb)
	} else {
		read("imdb", nameIMDb)
	}
	return ids
}

// byNameIDs is the title that has one of the ids a name carries. Without
// one, left are the titles it may still name: not those with another id.
func byNameIDs(ids map[string]string, rows []parseRow, refs []mediafiles.TitleRef) (found *mediafiles.TitleRef, left []mediafiles.TitleRef) {
	if len(ids) == 0 {
		return nil, refs
	}
	for i, x := range rows {
		other := false
		for key, id := range ids {
			has := strings.ToLower(x.SourceIDs[key])
			if has == id {
				return &refs[i], nil
			}
			other = other || has != ""
		}
		if !other {
			left = append(left, refs[i])
		}
	}
	return nil, left
}

// matched is the one Library title a parse names; a guess is not enough for
// an answer that callers take ids from (parseShow settles shared names).
func matched(p releasename.Result, refs []mediafiles.TitleRef) *mediafiles.TitleRef {
	if t := sureMatch(p, refs); t != nil {
		return t
	}
	if q, ok := beforeAKA(p); ok {
		return sureMatch(q, refs)
	}
	return nil
}

// beforeAKA reads "Show AKA Other Name 1999" as "Show".
func beforeAKA(p releasename.Result) (releasename.Result, bool) {
	name, _, ok := strings.Cut(p.Title.Value, " AKA ")
	if ok && name != "" {
		p.Title.Value = name
		return p, true
	}
	return p, false
}

func sureMatch(p releasename.Result, refs []mediafiles.TitleRef) *mediafiles.TitleRef {
	m := mediafiles.MatchRelease(p, refs)
	if m.Title == nil || (m.Conf != releasename.Sure && m.Conf != releasename.Likely) {
		return nil
	}
	return m.Title
}

// showsOfName are the Library shows named like a show release (of the year
// it names, if it names one).
func showsOfName(p releasename.Result, refs []mediafiles.TitleRef) []mediafiles.TitleRef {
	if q, ok := beforeAKA(p); ok {
		p = q
	}
	want := releasename.CleanName(p.Title.Value)
	var out []mediafiles.TitleRef
	for _, t := range refs {
		if (p.Year.Value == 0 || t.Year == p.Year.Value) &&
			(releasename.SameName(t.Name, want) || slices.ContainsFunc(t.Aliases, func(a string) bool { return releasename.SameName(a, want) })) {
			out = append(out, t)
		}
	}
	return out
}

// parseMovie answers for the Radarr side. A name that reads as a show
// episode is no movie, so it is answered with nothing but its title.
func (h *handler) parseMovie(r *http.Request, name string, refs []mediafiles.TitleRef, titles []parseRow, out map[string]any) error {
	p := releasename.Parse(name, releasename.Hints{})
	if p.IsShow() || p.Music != nil || p.Title.Value == "" {
		return nil
	}
	ids := nameIDs("radarr", name)
	found, left := byNameIDs(ids, titles, refs)
	if found == nil {
		found = matched(p, left)
	}
	out["parsedMovieInfo"] = parsedMovie(name, p, ids)
	out["languages"] = parsedLanguages("radarr", p)
	if found == nil {
		return nil
	}
	ms, err := h.loadMovies(r.Context(), false, "id = ?", found.ID)
	if err != nil || len(ms) == 0 {
		return err
	}
	out["movie"] = ms[0]
	return nil
}

// parsedMovie is a movie name read the way Radarr's parsedMovieInfo shows it.
func parsedMovie(name string, p releasename.Result, ids map[string]string) map[string]any {
	release := videoExt.ReplaceAllString(name, "")
	title := p.Title.Value
	return map[string]any{
		"movieTitle": title, "primaryMovieTitle": title, "movieTitles": []string{title},
		"originalTitle": name, "releaseTitle": release, "simpleReleaseTitle": release,
		"quality":      parsedQuality("radarr", p),
		"languages":    parsedLanguages("radarr", p),
		"releaseGroup": p.Group.Value, "releaseHash": releaseHash(release), "edition": strings.Join(p.Edition, " "),
		"year": p.Year.Value, "imdbId": ids["imdb"], "tmdbId": atoi64(ids["tmdb"]),
	}
}

// parsedQuality names a parse's quality as the old apps do; REPACK and
// PROPER raise the revision.
func parsedQuality(side string, p releasename.Result) map[string]any {
	name := qualityName(p.Source.Value, p.Resolution.Value)
	if p.Source.Value == "" && p.Resolution.Value > 0 {
		// No source: the old apps read it as broadcast TV.
		name = "SDTV"
		if p.Resolution.Value >= 720 {
			name = fmt.Sprintf("HDTV-%dp", p.Resolution.Value)
		}
	}
	q := fullQuality(side, name, p.Resolution.Value)
	if p.Fix > 0 {
		q["revision"] = map[string]any{"version": 1 + p.Fix, "real": 0, "isRepack": repackTag.MatchString(p.Original)}
	}
	return q
}

// parseShow answers for the Sonarr side. A name that is no show episode
// is answered with nothing but its title.
func (h *handler) parseShow(r *http.Request, name string, refs []mediafiles.TitleRef, titles []parseRow, out map[string]any) error {
	p := releasename.Parse(name, releasename.Hints{})
	found, refs := byNameIDs(nameIDs("sonarr", name), titles, refs)
	byID := found != nil
	if !byID && p.IsShow() {
		found = matched(p, refs)
	}
	if found == nil || !p.IsShow() {
		// Read again as a show name ("Show - 12" is an episode number), where
		// a season may go by its name ("Show Rising - 03").
		// A film may be called like a show and its season ("Show Rising 2012").
		film := !p.IsShow() && p.Year.Value > 0
		mediafiles.AddSeasonNames(r.Context(), h.Store.Read(), refs)
		if q := mediafiles.ParseForLibrary(name, releasename.Hints{Show: true}, refs); q.IsShow() && !(film && mediafiles.IsPack(q)) {
			if !byID {
				found = matched(q, refs)
			}
			if found != nil || !p.IsShow() {
				p = q
			}
		}
	}
	if !p.IsShow() || p.Title.Value == "" {
		return nil
	}
	out["parsedEpisodeInfo"] = parsedEpisode(name, p)
	out["languages"] = parsedLanguages("sonarr", p)
	eps := []episode{}
	var err error
	if found != nil {
		if eps, err = h.parsedEpisodes(r, found.ID, p); err != nil {
			return err
		}
	} else if same := showsOfName(p, refs); len(same) > 1 {
		// Several shows of one name: the one that holds what the name gives.
		// When more do, the name does not tell which.
		for i := range same {
			held, err := h.parsedEpisodes(r, same[i].ID, p)
			if err != nil {
				return err
			}
			if len(held) == 0 {
				continue
			}
			if found != nil {
				return nil
			}
			found, eps = &same[i], held
		}
	}
	if found == nil {
		return nil
	}
	ss, err := h.loadSeries(r.Context(), "id = ?", found.ID)
	if err != nil || len(ss) == 0 {
		return err
	}
	out["series"], out["episodes"] = ss[0], eps
	return nil
}

// parsedEpisodes are the episodes of a show a parse names, picked the way
// the import picks them, so other numberings, whole seasons and episode
// names count too. When some of a name's episodes are not in the Library,
// it answers the others, as Sonarr does.
func (h *handler) parsedEpisodes(r *http.Request, titleID int64, p releasename.Result) ([]episode, error) {
	items, err := library.EpisodeRows(r.Context(), h.Store.Read(), library.EpisodeFilter{Where: "title_id = ?", Args: []any{titleID}})
	if err != nil {
		return nil, err
	}
	refs := make([]mediafiles.EpisodeRef, len(items))
	for i, it := range items {
		refs[i] = mediafiles.RefOf(it)
	}
	found, _ := mediafiles.MatchEpisodes(p, "", refs)
	if len(found) == 0 && len(p.Show.Episodes)+len(p.Show.Absolute) > 1 {
		one, sh := p, *p.Show
		one.Show = &sh
		try := func() {
			e, _ := mediafiles.MatchEpisodes(one, "", refs)
			found = append(found, e...)
		}
		if p.Kind.Value == releasename.KindAbsolute {
			for _, n := range p.Show.Absolute {
				sh.Absolute = []int{n}
				try()
			}
		} else {
			for _, n := range p.Show.Episodes {
				sh.Episodes = []int{n}
				try()
			}
		}
	}
	if len(found) == 0 {
		return []episode{}, nil
	}
	// Read whole, not only the found ones: a season's and a show's last
	// episode are told by the others.
	all, err := h.episodesWhere(r.Context(), "title_id = ?", titleID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(e episode) bool {
		return !slices.ContainsFunc(found, func(f mediafiles.EpisodeRef) bool { return f.ItemID == e.ID })
	}), nil
}

// parsedEpisode is a show name read the way Sonarr's parsedEpisodeInfo shows it.
func parsedEpisode(name string, p releasename.Result) map[string]any {
	sh := p.Show
	season := 0
	if len(sh.Seasons) > 0 {
		season = sh.Seasons[0]
	}
	nums := func(l []int) []int {
		if l == nil {
			return []int{}
		}
		return l
	}
	release := videoExt.ReplaceAllString(name, "")
	whole := mediafiles.IsPack(p)
	kind := "singleEpisode"
	switch {
	case whole:
		kind = "seasonPack"
	case len(sh.Episodes) > 1 || len(sh.Absolute) > 1:
		kind = "multiEpisode"
	}
	title := p.Title.Value
	info := map[string]any{
		"releaseTitle": release, "seriesTitle": title,
		"seriesTitleInfo": map[string]any{"title": title, "titleWithoutYear": title, "year": p.Year.Value},
		"quality":         parsedQuality("sonarr", p),
		"seasonNumber":    season, "episodeNumbers": nums(sh.Episodes), "absoluteEpisodeNumbers": nums(sh.Absolute),
		"specialAbsoluteEpisodeNumbers": []int{}, "languages": parsedLanguages("sonarr", p),
		"fullSeason": whole, "isPartialSeason": false, "isMultiSeason": len(sh.Seasons) > 1,
		"isSeasonExtra": false, "isSplitEpisode": false, "isMiniSeries": false, "special": sh.Special,
		"releaseGroup": p.Group.Value, "releaseHash": releaseHash(release), "seasonPart": 0, "releaseType": kind,
		"isDaily": sh.AirDate != "", "isAbsoluteNumbering": len(sh.Absolute) > 0 && len(sh.Seasons) == 0,
		"isPossibleSpecialEpisode": sh.Special, "isPossibleSceneSeasonSpecial": false,
	}
	if sh.AirDate != "" {
		info["airDate"] = sh.AirDate
	}
	return info
}
