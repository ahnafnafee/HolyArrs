package sources

import (
	"context"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The held better copies of a Title: each held Release beside the files in
// the Library it would replace.

// HeldFile is a file in the Library, read and scored the way the Pick rules
// score a Release.
type HeldFile struct {
	Size   int64        `json:"size"`
	Step   string       `json:"step,omitempty"`
	Points int          `json:"points"`
	Read   *ReleaseRead `json:"read,omitempty"`
}

// HeldBetter is one held Release that would replace files in the Library.
type HeldBetter struct {
	Release ReleaseView `json:"release"`
	// SlotID is the Slot to choose the Release for; absent when it waits for
	// several, so choosing it fills all of them.
	SlotID *int64 `json:"slot_id,omitempty"`
	// SlotIDs are the Slots a pack would replace; choose is kept to them.
	SlotIDs []int64    `json:"slot_ids"`
	Version string     `json:"version,omitempty"`
	Episode string     `json:"episode,omitempty"` // shows: the episodes it would replace
	Files   []HeldFile `json:"files"`
}

func (h *Handlers) heldBetterCopies(w http.ResponseWriter, r *http.Request) {
	t, ok := h.Catalog.TitleFromPath(w, r)
	if !ok {
		return
	}
	out, err := h.heldBetter(r.Context(), t)
	if err != nil {
		webserver.Internal(w, "sources", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"held": out})
}

func (h *Handlers) heldBetter(ctx context.Context, t mediafiles.Title) ([]HeldBetter, error) {
	db := h.Store.Read()
	slots, err := mediafiles.HeldSlotsOfTitle(ctx, db, t.ID)
	if err != nil {
		return nil, err
	}
	var order []int64
	bySlot := map[int64][]mediafiles.Slot{}
	for _, s := range slots {
		id := *s.HeldReleaseID
		if bySlot[id] == nil {
			order = append(order, id)
		}
		bySlot[id] = append(bySlot[id], s)
	}
	out := []HeldBetter{}
	for _, id := range order {
		row := HeldBetter{Files: []HeldFile{}}
		var replaced []int64
		var labels []string
		seen := map[int64]bool{}
		for _, s := range bySlot[id] {
			if s.FileID == nil {
				continue
			}
			var f mediafiles.File
			if database.Get(ctx, db, "files", *s.FileID, &f) != nil || f.State != "present" {
				continue
			}
			var v mediafiles.Version
			var pr mediafiles.PickRules
			if database.Get(ctx, db, "versions", s.VersionID, &v) != nil {
				continue
			}
			replaced = append(replaced, s.ID)
			if !slices.Contains(labels, v.Label) {
				labels = append(labels, v.Label)
			}
			// One file can fill several episodes; it is compared once.
			if seen[f.ID] {
				continue
			}
			seen[f.ID] = true
			hf := heldFileOf(f, v)
			if database.Get(ctx, db, "pick_rules", v.PickRulesID, &pr) == nil {
				points := library.ScoreSlotFile(f, v, t, pr.Body)
				hf.Step, hf.Points = points.Step, points.Points
			}
			row.Files = append(row.Files, hf)
		}
		// Waiting only for missing copies is no better copy of anything.
		if len(replaced) == 0 {
			continue
		}
		row.Version = strings.Join(labels, ", ")
		var rel domain.Release
		if err := database.Get(ctx, db, "releases", id, &rel); err != nil {
			return nil, err
		}
		vs := []ReleaseView{releaseView(rel)}
		h.named(ctx, vs)
		row.Release = limitViews(ctx, db, vs, time.Now().UTC())[0]
		row.SlotIDs = replaced
		if len(bySlot[id]) == 1 {
			row.SlotID = &bySlot[id][0].ID
		}
		if t.Kind == "show" {
			row.Episode = h.Catalog.EpisodeLabels(ctx, replaced)
		}
		out = append(out, row)
	}
	return out, nil
}

// heldFileOf reads a file by the name the judge reads it by.
func heldFileOf(f mediafiles.File, v mediafiles.Version) HeldFile {
	name := strings.TrimSuffix(path.Base(f.RelativePath), path.Ext(f.RelativePath))
	if f.ReleaseName != nil && *f.ReleaseName != "" {
		name = *f.ReleaseName
	}
	p := releasename.Parse(mediafiles.JudgeName(name, f.MediaInfo), releasename.Hints{})
	read := readOfResult(p)
	if audio := mediafiles.FileLanguages(f.MediaInfo, v.AudioLanguages); len(audio) > 0 {
		read.Languages = audio
	}
	if read.Group == "" {
		read.Group = f.ReleaseGroup()
	}
	return HeldFile{Size: f.Size, Read: read}
}

// ChooseFor sends a pack to the given Slots only, those its name matched, so it replaces no more than the person was shown.
func (s *Searcher) ChooseFor(ctx context.Context, releaseID int64, slotIDs []int64, force bool, by domain.Actor) (Choice, error) {
	var rel domain.Release
	if err := database.Get(ctx, s.Store.Read(), "releases", releaseID, &rel); err != nil {
		return Choice{}, ErrNoRelease
	}
	ids := slices.DeleteFunc(slices.Clone(slotIDs), func(id int64) bool { return !slices.Contains(rel.MatchedSlotIDs, id) })
	switch len(ids) {
	case 0:
		return Choice{}, ErrNoSlot
	case 1:
		return s.Choose(ctx, releaseID, ids[0], force, by)
	}
	if isDiscography(rel.Name, rel.Size) {
		defer s.lockDiscography(ctx)()
	}
	return s.chooseMany(ctx, rel, ids, nil, false, force, nil, by)
}
