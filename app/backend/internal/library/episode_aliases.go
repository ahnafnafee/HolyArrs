package library

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	// maxParts is the most old episodes one episode here is made of. More of
	// one name on one day is a show that repeats its names, not a split.
	maxParts = 4
	// maxExamples is how many aliases the report names.
	maxExamples = 3
)

// AliasReport says what planning the aliases of one show made of the old
// app's list.
type AliasReport struct {
	Aliased  int      // numbers of the old app that now name an episode here
	LeftOut  int      // numbers of episodes found here that make no safe alias
	Examples []string // a few of the aliases made, as "S04E15 on S04E14"
}

// Note is the report's words for the aliases made, "" when none were.
func (r AliasReport) Note() string {
	if r.Aliased == 0 {
		return ""
	}
	d := fmt.Sprintf("; %d old app episode numbers kept as other names for episodes here (%s", r.Aliased, strings.Join(r.Examples, ", "))
	if r.Aliased > len(r.Examples) {
		d += ", ..."
	}
	d += ")"
	if r.LeftOut > 0 {
		d += fmt.Sprintf("; %d more name another episode here, or only half of one, and were left out", r.LeftOut)
	}
	return d
}

// planAliases says which episodes here an older app gives another number.
// An old episode is one here as its files are placed (sameEpisode: air day
// and name). Several old ones can be one here only as its parts, numbered in
// a row from the first. A number that is another episode's own makes no
// alias, as it could only name the wrong one.
func planAliases(eps []mediafiles.Item, old []OldEpisode) (map[int64]mediafiles.EpisodeAlias, AliasReport) {
	var rep AliasReport
	names := map[string]int{}
	for _, o := range old {
		names[plainName(o.Title)]++
	}
	type found struct {
		OldEpisode
		part int
	}
	index, here := indexEpisodes(eps), map[int64][]found{}
	for _, o := range old {
		if id, part := sameEpisode(o, index, names); id != 0 && o.Number > 0 {
			here[id] = append(here[id], found{o, part})
		}
	}
	owner := numberOwners(eps)
	out := map[int64]mediafiles.EpisodeAlias{}
	for _, e := range eps {
		list := here[e.ID]
		if len(list) == 0 {
			continue
		}
		slices.SortFunc(list, func(a, b found) int { return cmp.Or(cmp.Compare(a.Season, b.Season), cmp.Compare(a.Number, b.Number)) })
		first, last := list[0], list[len(list)-1]
		var other []OldEpisode // the numbers the episode does not have itself
		safe := len(list) <= maxParts && first.Season == last.Season && (first.part == 0 || first.part == 1 && len(list) > 1)
		if last.part > 0 && slices.ContainsFunc(old, func(o OldEpisode) bool { return nextPart(last.OldEpisode, o) }) {
			safe = false // it goes on in a part that is not found here
		}
		for i, o := range list {
			safe = safe && o.Number == first.Number+i
			switch owner[[2]int{o.Season, o.Number}].ID {
			case e.ID:
			case 0:
				other = append(other, o.OldEpisode)
			default:
				other, safe = append(other, o.OldEpisode), false
			}
		}
		if len(other) == 0 {
			continue
		}
		if !safe {
			rep.LeftOut += len(other)
			continue
		}
		a := mediafiles.EpisodeAlias{Season: first.Season, Episode: first.Number}
		if len(list) > 1 {
			a.Through = last.Number
		}
		out[e.ID] = a
		rep.Aliased += len(other)
		for _, o := range other {
			if len(rep.Examples) < maxExamples {
				rep.Examples = append(rep.Examples, fmt.Sprintf("S%02dE%02d on %s", o.Season, o.Number, mediafiles.RefOf(e).Label()))
			}
		}
	}
	return out, rep
}

// nextPart says b is the part after a of one episode ("(2)" after "(1)").
func nextPart(a, b OldEpisode) bool {
	f, g := releasename.FormOf(a.Title), releasename.FormOf(b.Title)
	return b.Season == a.Season && b.Number == a.Number+1 && g.Part == f.Part+1 && g.Base == f.Base
}

// SetEpisodeAliases records how an older app numbers a show's episodes (see
// planAliases). The list is the show's whole one, so it replaces what an
// earlier move recorded. A refresh leaves aliases alone; Change match clears
// them.
func (s *Service) SetEpisodeAliases(ctx context.Context, titleID int64, old []OldEpisode, by domain.Actor) (AliasReport, error) {
	var rep AliasReport
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		eps, err := mediafiles.TitleEpisodes(ctx, tx, titleID)
		if err != nil {
			return err
		}
		var plan map[int64]mediafiles.EpisodeAlias
		plan, rep = planAliases(eps, old)
		for i := range eps {
			e := &eps[i]
			a := plan[e.ID]
			if a == e.Numbers.OtherNumber() {
				continue
			}
			if e.Numbers.Alias = &a; a.Episode == 0 {
				e.Numbers.Alias = nil
			}
			if err := database.Update(tx, "items", e, by); err != nil {
				return err
			}
		}
		return nil
	})
	return rep, err
}
