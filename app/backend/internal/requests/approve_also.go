package requests

import (
	"context"
	"log"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// AlsoCopy is one further copy added with an approval: its line of what
// people can ask for, and the approver's Pick rules and Library folder (zero
// values as for an ask of that line).
type AlsoCopy struct {
	Quality         string `json:"quality"`
	PickRulesID     int64  `json:"pick_rules_id"`
	LibraryFolderID int64  `json:"library_folder_id"`

	// added: put in already, before the ask's own copy.
	added bool
}

// AlsoNotAdded is said to an approver whose ask was approved but whose
// further copy could not be added.
const AlsoNotAdded = "The request was approved, but the other copy could not be added. Add it from the title's page."

// checkAlso refuses further copies that could not be added, before the ask is
// decided.
func checkAlso(ctx context.Context, db querier, lines []QualityLine, kind, approved string, also []AlsoCopy) error {
	// One copy a line, the approved one included, so no more copies than lines.
	seen := map[string]bool{approved: true}
	for _, c := range also {
		if _, ok := lineByID(lines, c.Quality); !ok || seen[c.Quality] {
			return ErrQualityNotOffered
		}
		seen[c.Quality] = true
		if c.Quality != QualityFourK {
			continue
		}
		if ok, err := FourKReady(ctx, db, kind); err != nil {
			return err
		} else if !ok {
			return ErrNoFourKRules
		}
	}
	return nil
}

// addAlso adds the further copies of an approved movie or show the way an ask
// of each line would. It says false when one could not be added.
func (s *Service) addAlso(ctx context.Context, a domain.Ask, also []AlsoCopy, by Person) bool {
	if len(also) == 0 || a.Kind == "artist" || a.State != domain.AskApproved || a.TitleID == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), approveAddLimit)
	defer cancel()
	set, err := ReadSettings(ctx, s.Store.Read())
	if err != nil {
		log.Printf("asks: further copies of ask %d: %v", a.ID, err)
		return false
	}
	lines, err := qualityLines(ctx, s.Store.Read(), set, a.Kind)
	if err != nil {
		log.Printf("asks: further copies of ask %d: %v", a.ID, err)
		return false
	}
	ok := true
	for _, c := range also {
		l, found := lineByID(lines, c.Quality)
		if !found || c.added {
			continue
		}
		if err := s.addOneCopy(ctx, a, set, l, c, by); err != nil {
			log.Printf("asks: further copy %s of ask %d: %v", c.Quality, a.ID, err)
			ok = false
		}
	}
	return ok
}

// addOneCopy adds one further copy of ask a's title the way an ask of line l
// would. A copy already there is left as it is.
func (s *Service) addOneCopy(ctx context.Context, a domain.Ask, set Settings, l QualityLine, c AlsoCopy, by Person) error {
	b := a
	withQuality(&b, l)
	b.LibraryFolderID = nil
	opt := ApproveOptions{PickRulesID: c.PickRulesID, LibraryFolderID: c.LibraryFolderID, chosen: c.PickRulesID != 0}
	var err error
	if b.Kind == "show" {
		_, _, err = s.addShowForAsk(ctx, b, set, opt, by)
	} else {
		_, _, err = s.addForAsk(ctx, b, set, opt, by)
	}
	return err
}
