package shows

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// SetSeasonWords saves the other names Releases give a season of a show
// ("Big Bang Mission"), so a search asks for them and a Release named that way
// is read as this season. A name may start at a later number when the
// season before has it too. An empty list takes them away.
func (s *Service) SetSeasonWords(ctx context.Context, titleID int64, number int, words []mediafiles.SeasonWord, by domain.Actor) error {
	var t mediafiles.Title
	var clean []mediafiles.SeasonWord
	changed := false
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "titles", titleID, &t); err != nil {
			return err
		}
		if t.Kind != "show" {
			return library.ErrNotShow
		}
		if t.EpisodeGroupID != nil && *t.EpisodeGroupID != "" && len(words) > 0 {
			return library.ErrBadSeasonWords // its page lists the order's seasons, not the show's own
		}
		parts, err := mediafiles.PartsOfTitle(ctx, tx, titleID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(parts, func(p mediafiles.Part) bool { return p.Kind == "season" && p.Number != nil && *p.Number == number })
		if i < 0 {
			return library.ErrNoSuchSeason
		}
		ref := mediafiles.TitleRef{ID: t.ID, Name: t.SearchName(), Aliases: t.SearchAliases(), Kind: "show"}
		var ok bool
		if clean, ok = mediafiles.CleanSeasonWords(words, number, ref, parts); !ok {
			return library.ErrBadSeasonWords
		}
		if changed = !slices.Equal(clean, parts[i].OtherNames); !changed {
			return nil
		}
		parts[i].OtherNames = clean
		return database.Update(tx, "parts", &parts[i], by)
	})
	if err != nil || !changed {
		return err
	}
	s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventSeasonChanged, TitleID: &titleID,
		Summary: fmt.Sprintf("%s season %d: search names changed", t.Name, number), Data: map[string]any{"season": number, "other_names": clean},
		GroupKey: library.GroupKey(titleID)})
	return nil
}
