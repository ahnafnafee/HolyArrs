package requests

import (
	"cmp"
	"context"
	"errors"
	"log"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A 4K choice over the Movies and TV defaults, for anime and for an Outside
// list: follow them (empty), add a 4K copy, or add none.
const (
	FourKOn  = "on"
	FourKOff = "off"
)

// ErrAnimeNoFourK stops the approval of a 4K ask for an anime that gets no
// 4K copy.
var ErrAnimeNoFourK = errors.New("anime gets no 4K copy on this server: turn this request down, or change Request rules")

// ErrAnimeFourK refuses an unknown anime 4K choice.
var ErrAnimeFourK = errors.New("the anime 4K choice must be empty, on or off")

// animeSet is the Request rules for anime of one kind.
type animeSet struct {
	folder, rules           int64
	fourK                   string
	fourKFolder, fourKRules int64
}

func (s Settings) anime(kind string) animeSet {
	if kind == "show" {
		return animeSet{s.ShowAnimeLibraryFolderID, s.ShowAnimePickRulesID, s.ShowAnimeFourK, s.ShowAnimeFourKLibraryFolderID, s.ShowAnimeFourKPickRulesID}
	}
	return animeSet{s.AnimeLibraryFolderID, s.AnimePickRulesID, s.AnimeFourK, s.AnimeFourKLibraryFolderID, s.AnimeFourKPickRulesID}
}

// animePlace answers the Request settings an ask is approved with, and for
// an anime title the anime rules of its kind, which stand in for the usual
// ones: the folder and quality for a new title and for a copy with none of
// its own, and the 4K folder and quality. A person's own folders (personal)
// stand before the anime folders; the anime qualities still apply. A folder
// the approver picked wins, and with no anime rule nothing is looked up.
//
// A lookup that fails stops the approval, like any failed lookup of a new
// title. For a title already in the Library (inLibrary) it is only logged
// and the usual settings are kept, so those approvals never start to depend
// on the metadata server.
func (s *Service) animePlace(ctx context.Context, a domain.Ask, set Settings, opt ApproveOptions, inLibrary, personal bool) (Settings, bool, error) {
	an := set.anime(a.Kind)
	if a.FourK && an.fourK == FourKOff {
		anime, err := s.isAnime(ctx, a)
		if err != nil || anime {
			return set, false, cmp.Or(err, ErrAnimeNoFourK)
		}
	}
	if personal || opt.LibraryFolderID != 0 {
		an.folder, an.fourKFolder = 0, 0
	}
	if an == (animeSet{}) {
		return set, false, nil
	}
	anime, err := s.isAnime(ctx, a)
	if err != nil && inLibrary {
		log.Printf("asks: anime check of ask %d: %v", a.ID, err)
		return set, false, nil
	}
	if err != nil || !anime {
		return set, false, err
	}
	db := s.Store.Read()
	use := func(table string, id, old int64) int64 {
		if library.UsableDefault(ctx, db, table, a.Kind, id) {
			return id
		}
		return old
	}
	if a.Kind == "show" {
		set.ShowLibraryFolderID = cmp.Or(an.folder, set.ShowLibraryFolderID)
		set.ShowPickRulesID = use("pick_rules", an.rules, set.ShowPickRulesID)
		set.ShowFourKLibraryFolderID = cmp.Or(an.fourKFolder, set.ShowFourKLibraryFolderID)
		set.ShowFourKPickRulesID = use("pick_rules", an.fourKRules, set.ShowFourKPickRulesID)
	} else {
		set.LibraryFolderID = cmp.Or(an.folder, set.LibraryFolderID)
		set.PickRulesID = use("pick_rules", an.rules, set.PickRulesID)
		set.FourKLibraryFolderID = cmp.Or(an.fourKFolder, set.FourKLibraryFolderID)
		set.FourKPickRulesID = use("pick_rules", an.fourKRules, set.FourKPickRulesID)
	}
	return set, true, nil
}

// askCopies is the copy choice for a title an approval adds: the Movies and
// TV defaults, with the request folders and qualities where the defaults name
// none, and the anime 4K choice over both.
func (s *Service) askCopies(ctx context.Context, kind string, set Settings, anime bool) (library.Copies, error) {
	c, err := library.DefaultCopies(ctx, s.Store.Read(), kind)
	if err != nil {
		return c, err
	}
	plainFolder, plainRules := set.LibraryFolderID, set.PickRulesID
	fourKFolder, fourKRules := set.FourKLibraryFolderID, set.FourKPickRulesID
	if kind == "show" {
		plainFolder, plainRules = set.ShowLibraryFolderID, set.ShowPickRulesID
		fourKFolder, fourKRules = set.ShowFourKLibraryFolderID, set.ShowFourKPickRulesID
	}
	c.Folder, c.Rules = cmp.Or(plainFolder, c.Folder), cmp.Or(plainRules, c.Rules)
	choice := ""
	if anime {
		choice = set.anime(kind).fourK
	}
	switch {
	case choice == FourKOff:
		c.FourK = false
	case anime:
		c.FourK = c.FourK || choice == FourKOn
		c.FourKFolder, c.FourKRules = cmp.Or(fourKFolder, c.FourKFolder), cmp.Or(fourKRules, c.FourKRules)
	default:
		c.FourKFolder, c.FourKRules = cmp.Or(c.FourKFolder, fourKFolder), cmp.Or(c.FourKRules, fourKRules)
	}
	return c, nil
}

// animeLine puts an ask for the 4K copy of an anime that gets none on the
// Standard line. A lookup that fails leaves the line as it is.
func (s *Service) animeLine(ctx context.Context, a domain.Ask, q QualityLine) (QualityLine, error) {
	if q.ID != QualityFourK {
		return q, nil
	}
	set, err := ReadSettings(ctx, s.Store.Read())
	if err != nil || set.anime(a.Kind).fourK != FourKOff {
		return q, err
	}
	anime, err := s.isAnime(ctx, a)
	if err != nil {
		log.Printf("asks: anime check for a 4K ask: %v", err)
		return q, nil
	}
	if !anime {
		return q, nil
	}
	plain, err := builtInLine(ctx, s.Store.Read(), a.Kind, false)
	if err != nil || plain.ID == "" {
		// No Standard line to put it on: the ask stays as it was asked.
		return q, err
	}
	return plain, nil
}
