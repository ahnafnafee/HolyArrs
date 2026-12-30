package shows

import (
	"context"
	"database/sql"
	"maps"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// ListedEpisodes is a source's episode list as Items that are not stored,
// each with its place in the list (from 1) as id.
func ListedEpisodes(sh metadata.Show) []mediafiles.Item {
	var out []mediafiles.Item
	seen := map[[2]int]bool{}
	for i, e := range sh.Episodes {
		key := [2]int{e.Season, e.Number}
		if e.Number <= 0 || seen[key] {
			continue
		}
		seen[key] = true
		it := mediafiles.Item{Kind: "episode", Numbers: mediafiles.Numbers{Season: &e.Season, Episode: &e.Number}, AirDate: e.AirDate}
		it.ID = int64(i + 1)
		if e.AltSeason > 0 && e.AltEpisode > 0 {
			it.Numbers.AltSeason, it.Numbers.AltEpisode = &e.AltSeason, &e.AltEpisode
		}
		if e.Name != "" {
			it.Name = &e.Name
		}
		if e.AirDay != "" {
			it.AirDay = &e.AirDay
		}
		out = append(out, it)
	}
	return out
}

// switchPlan is what a change of details source does to a show's rows: two
// sources can number its episodes otherwise, so a row follows its episode, not
// its number.
type switchPlan struct {
	source string
	parts  map[string][]string // an episode kept as one that is several there: its first id to the others
	keep   map[string]bool     // whether any row of an episode was kept up to date
	files  map[int64]bool      // Files whose Slots changed
}

// planSwitchTx finds each stored episode in the new source's list and gives
// its row that source's id, which syncShowTx goes by. No File leaves its row:
// a row with no episode there is kept, flagged, while a File or Download holds
// it, and finds its episode again when the show goes back. It gives nil when
// the list has no ids to go by.
func planSwitchTx(ctx context.Context, tx *sql.Tx, titleID int64, sh metadata.Show, by domain.Actor) (*switchPlan, error) {
	listed := ListedEpisodes(sh)
	idOf, at, numbers := map[int64]string{}, map[string]int64{}, map[[2]int]bool{}
	for _, e := range listed {
		id := sh.Episodes[e.ID-1].ID
		if id == "" {
			return nil, nil
		}
		idOf[e.ID], at[id], numbers[[2]int{*e.Numbers.Season, *e.Numbers.Episode}] = id, e.ID, true
	}
	if len(listed) == 0 {
		return nil, nil
	}
	items, err := database.Select[mediafiles.Item](ctx, tx, "items", `title_id = ? AND kind = 'episode'
		ORDER BY dropped_at IS NOT NULL, json_extract(numbers, '$.season'), json_extract(numbers, '$.episode')`, titleID)
	if err != nil {
		return nil, err
	}
	known := map[int64]int64{}
	for _, it := range items {
		if n, ok := at[it.SourceIDs[sh.Source]]; ok {
			known[it.ID] = n
		}
	}
	pairs := library.PairEpisodes(items, listed, known)
	p := &switchPlan{source: sh.Source, parts: map[string][]string{}, keep: map[string]bool{}, files: map[int64]bool{}}
	owner := map[string]int64{} // the row each episode there is
	for i := range items {
		it := &items[i]
		var ids []string
		for _, n := range pairs[it.ID] {
			ids = append(ids, idOf[n])
		}
		was := it.SourceIDs[sh.Source]
		it.SourceIDs = maps.Clone(it.SourceIDs)
		if it.SourceIDs == nil {
			it.SourceIDs = map[string]string{}
		}
		delete(it.SourceIDs, sh.Source)
		if len(ids) > 0 {
			p.keep[ids[0]] = p.keep[ids[0]] || it.KeepUpToDate
		}
		switch {
		case len(ids) > 0 && owner[ids[0]] == 0:
			owner[ids[0]], p.parts[ids[0]], it.SourceIDs[sh.Source] = it.ID, ids[1:], ids[0]
			if was == ids[0] {
				continue
			}
		case len(ids) > 0:
			// A later part of an episode that is one there: its Slots join the
			// first part's, but for a File or Download of its own.
			files, err := mediafiles.JoinSlotsTx(ctx, tx, it.ID, owner[ids[0]])
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				p.files[f] = true
			}
		}
		if n := it.Numbers; it.SourceIDs[sh.Source] == "" && n.Season != nil && n.Episode != nil && numbers[[2]int{*n.Season, *n.Episode}] {
			free := -int(it.ID)
			it.Numbers.Episode = &free // its number is another episode's there
		}
		if err := database.Update(tx, "items", it, by); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// finishTx runs after the rows took the new source's list: an episode that is
// several there keeps its choices and its File on all of them.
func (p *switchPlan) finishTx(ctx context.Context, tx *sql.Tx, titleID int64, by domain.Actor) error {
	if p == nil {
		return nil
	}
	items, err := database.Select[mediafiles.Item](ctx, tx, "items", "title_id = ? AND kind = 'episode' AND dropped_at IS NULL", titleID)
	if err != nil {
		return err
	}
	row := map[string]*mediafiles.Item{}
	for i := range items {
		row[items[i].SourceIDs[p.source]] = &items[i]
	}
	for first, others := range p.parts {
		from := row[first]
		if from == nil {
			continue
		}
		for _, id := range append([]string{first}, others...) {
			it := row[id]
			if it == nil {
				continue
			}
			if it.KeepUpToDate != p.keep[first] {
				it.KeepUpToDate = p.keep[first]
				if err := database.Update(tx, "items", it, by); err != nil {
					return err
				}
			}
			if it.ID == from.ID {
				continue
			}
			files, err := mediafiles.ShareSlotsTx(ctx, tx, from.ID, it.ID)
			if err != nil {
				return err
			}
			for _, f := range files {
				p.files[f] = true
			}
		}
	}
	for f := range p.files {
		if err := mediafiles.RefreshFileSlotsTx(ctx, tx, f); err != nil {
			return err
		}
	}
	return nil
}
