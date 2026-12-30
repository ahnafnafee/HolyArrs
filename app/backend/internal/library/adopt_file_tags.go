package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// reTMDBTag reads the id tags Radarr reads in folder names: {tmdb-123},
// [tmdbid-123], {imdb-tt0113277}, [imdbid-tt0113277] and a bare tt0113277.
var reTMDBTag = regexp.MustCompile(`(?i)[\[{(]?(?:(tmdb|imdb)(?:id)?[-_=: ]?(tt\d+|\d+)|\b(tt\d{7,8})\b)[\]})]?`)

// TagID reads the first id tag of a movie or show folder name as
// "<source>:<id>"; an IMDb number without "tt" gets it.
func TagID(m []string) string {
	if len(m) > 3 && m[3] != "" {
		return "imdb:" + strings.ToLower(m[3])
	}
	kind, v := strings.ToLower(m[1]), strings.ToLower(m[2])
	if kind == "imdb" {
		return "imdb:tt" + strings.TrimPrefix(v, "tt")
	}
	if strings.HasPrefix(v, "tt") {
		return ""
	}
	return kind + ":" + v
}

// movieByTag is the movie the first of tags (from idTags) somebody knows names,
// with its other names; metadata.ErrNotFound when nobody knows any.
func movieByTag(ctx context.Context, md metadata.Provider, tags []string) (AdoptMatch, []string, error) {
	for _, id := range tags {
		m, err := md.Movie(ctx, id)
		if err == nil && m.IDs["tmdb"] != "" {
			return AdoptMatch{TMDB: m.IDs["tmdb"], Name: m.Name, Year: m.Year, Score: 1, Poster: m.Poster, ByID: true}, m.OtherNames, nil
		}
		if err != nil && !errors.Is(err, metadata.ErrNotFound) {
			return AdoptMatch{}, nil, err
		}
	}
	return AdoptMatch{}, nil, metadata.ErrNotFound
}

// idTags lists the ids in a folder or file name as TagID writes them, TMDB's
// before IMDb's. bracketed asks for those in brackets only.
func idTags(name string, bracketed bool) []string {
	var tmdb, imdb []string
	for _, m := range reTMDBTag.FindAllStringSubmatch(name, -1) {
		if bracketed && (!strings.ContainsAny(m[0][:1], "[{(") || !strings.ContainsAny(m[0][len(m[0])-1:], "]})")) {
			continue
		}
		if id := TagID(m); strings.HasPrefix(id, "tmdb:") {
			tmdb = append(tmdb, id)
		} else if id != "" {
			imdb = append(imdb, id)
		}
	}
	return append(tmdb, imdb...)
}

// fileTags lists the ids in brackets on file, the video that becomes the File
// of the movie folder rel: "8½ (1963)/8½ (1963) {tmdb-422}.mkv". There are none
// when the folder's own name has a tag, which comes first, and for a loose
// video, which is looked up by its own name.
func fileTags(rel, file string) []string {
	if file == "" || file == rel || reTMDBTag.MatchString(path.Base(rel)) {
		return nil
	}
	return idTags(path.Base(file), true)
}

// matchMovieFolder matches the movie folder rel by the id tag on its File,
// else by its name. A file whose movie has neither the folder's year nor its
// name may be in the wrong folder: its movie is offered first, to be checked.
func matchMovieFolder(ctx context.Context, md metadata.Provider, rel, file string, budget *int) (string, int, []AdoptMatch, error) {
	m, others, err := movieByTag(ctx, md, fileTags(rel, file))
	if errors.Is(err, metadata.ErrNotFound) {
		return matchCandidateWithBudget(ctx, md, rel, budget)
	}
	name, year := FolderName(matchingLookup(rel))
	if err != nil {
		return name, year, nil, err
	}
	fits := year != 0 && m.Year != 0 && max(year-m.Year, m.Year-year) <= 1 ||
		slices.ContainsFunc(append(others, m.Name), func(n string) bool { return NameScore(name, 0, n, 0) >= MatchUnsure })
	if fits {
		return name, year, []AdoptMatch{m}, nil
	}
	m.Score, m.ByID = MatchSure-0.01, false
	_, _, ms, err := matchCandidateWithBudget(ctx, md, rel, budget)
	if ctx.Err() != nil {
		return name, year, nil, err
	}
	ms = slices.DeleteFunc(ms, func(o AdoptMatch) bool { return o.TMDB == m.TMDB })
	if len(ms) > 0 && ms[0].Score >= MatchSure {
		m.Score = ms[0].Score // the file says one, the folder's name the other
	}
	return name, year, append([]AdoptMatch{m}, ms...), nil
}

// LibraryFirst moves the one title already in the Library to the front of
// the matches that fit a folder equally well: another folder of it is a
// likelier find than another title of the same name. owner gives a match's
// Library title, 0 for none.
func LibraryFirst(ms []AdoptMatch, owner func(AdoptMatch) (int64, error)) {
	if len(ms) < 2 || ms[1].Score != ms[0].Score {
		return
	}
	at := -1
	for i := 0; i < len(ms) && ms[i].Score == ms[0].Score && ms[i].Score >= MatchUnsure; i++ {
		id, err := owner(ms[i])
		ms[i].TitleID = id
		if err != nil || id != 0 && at >= 0 {
			return
		}
		if id != 0 {
			at = i
		}
	}
	if at > 0 {
		m := ms[at]
		copy(ms[1:at+1], ms[:at])
		ms[0] = m
	}
}

// matchDoubt says why the match of c must be checked by a person before the
// folder counts as one more copy of that title; "" when it is sure.
func matchDoubt(c *AdoptCandidate) string {
	label := func(m AdoptMatch) string {
		if m.Year == 0 {
			return m.Name
		}
		return fmt.Sprintf("%s (%d)", m.Name, m.Year)
	}
	switch {
	case c.Match == nil:
		return ""
	case c.Match.Score < MatchSure:
		return fmt.Sprintf("best match %s at %.0f%%; check it", label(*c.Match), c.Match.Score*100)
	case len(c.Others) > 0 && c.Others[0].Score >= c.Match.Score:
		return fmt.Sprintf("%s and %s both fit this folder name; check which one it is", label(*c.Match), label(c.Others[0]))
	}
	return ""
}

// RecordedOwner is the title a folder's videos are on record for as extra
// copies, 0 for none. A person said so, and only an id says otherwise, not a name.
func RecordedOwner(owners map[string]mediafiles.AdoptedFileOwner, fold bool, videos []AdoptVideo) int64 {
	for _, v := range videos {
		if o, ok := owners[FolderKey(v.Path, fold)]; ok {
			return o.TitleID
		}
	}
	return 0
}

// dropOthersNotes takes back what a scan recorded on another title about the
// folder just adopted (err nil), such as an earlier wrong guess.
func (s *Service) dropOthersNotes(ctx context.Context, lf mediafiles.LibraryFolder, folder string, id int64, err error) {
	if err != nil || id == 0 {
		return
	}
	if err := s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.DropOthersNotes(tx, lf.ID, id, folder) }); err != nil {
		log.Printf("adopt %s: notes on other titles stay: %v", folder, err)
	}
}
