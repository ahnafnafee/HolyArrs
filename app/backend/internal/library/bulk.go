package library

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// BulkMax is the most titles one bulk delete or relink takes.
const BulkMax = 1000

// BulkRemove is what deleting several titles does, added up, with each
// title's own plan.
type BulkRemove struct {
	Plans []RemovePlan `json:"plans"`
	// Files go to the holding folder (or are deleted for good with
	// DeleteAtOnce); Subtitles move with them; Bytes is the files' size.
	Files     int   `json:"files"`
	Subtitles int   `json:"subtitles"`
	Bytes     int64 `json:"bytes"`
	// Kept counts the files that stay on disk, by RemoveFile.Reason.
	Kept map[string]int `json:"kept"`
	// Protected names the titles that stay whole: they hold a protected copy.
	Protected       []string `json:"protected"`
	ActiveDownloads int      `json:"active_downloads"`
	HoldingDays     int      `json:"holding_days"`
	DeleteAtOnce    bool     `json:"delete_at_once"`
	// HandsOff: hands-off mode is on, so no file is touched.
	HandsOff bool       `json:"hands_off"`
	Applied  int        `json:"applied"`
	Failed   []BulkFail `json:"failed"`
}

// BulkFail is a title a bulk action left as it was, and why.
type BulkFail struct {
	TitleID int64  `json:"title_id"`
	Name    string `json:"name"`
	Error   string `json:"error"`
}

// RemoveMany works out (apply false) or carries out a delete of several
// titles with one choice, title by title. The delete holds the files all the
// way and plans again; a look does not wait for other work on files. A
// title with a protected copy stays whole; the others go on without it.
func (s *Service) RemoveMany(ctx context.Context, ids []int64, c RemoveChoice, apply bool, by domain.Actor) (BulkRemove, error) {
	if apply {
		unlock := s.Store.LockFiles()
		defer unlock()
	}
	db := s.Store.Read()
	out := BulkRemove{Plans: []RemovePlan{}, Kept: map[string]int{}, Protected: []string{}, Failed: []BulkFail{}, HandsOff: parts.HandsOff(ctx, db)}
	// The protection override is for one title on its own page, never a batch.
	c.AcknowledgeProtection = false
	for _, id := range uniqueIDs(ids) {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		var t mediafiles.Title
		if err := database.Get(ctx, db, "titles", id, &t); err != nil {
			if errors.Is(err, database.ErrNotFound) {
				out.Failed = append(out.Failed, BulkFail{TitleID: id, Error: "not in the Library"})
				continue
			}
			return out, err
		}
		if t.State == "removed" {
			continue
		}
		p, err := s.RemoveLocked(ctx, id, c, false, by)
		if err != nil {
			out.Failed = append(out.Failed, BulkFail{TitleID: id, Name: t.Name, Error: err.Error()})
			continue
		}
		out.HoldingDays, out.DeleteAtOnce = p.HoldingDays, p.DeleteAtOnce
		if p.Skipped {
			out.Protected = append(out.Protected, t.Name)
			out.addKept(p)
			out.Plans = append(out.Plans, p)
			continue
		}
		size := heldSize(ctx, db, p.Held)
		if apply {
			p, err = s.RemoveLocked(ctx, id, c, true, by)
			if err != nil {
				out.Failed = append(out.Failed, BulkFail{TitleID: id, Name: t.Name, Error: err.Error()})
				if p.TitleID == 0 {
					continue
				}
				size = heldSize(ctx, db, p.Held)
			} else {
				out.Applied++
			}
		}
		out.Files += len(p.Held)
		for _, h := range p.Held {
			out.Subtitles += len(h.Subtitles)
		}
		out.Bytes += size
		out.ActiveDownloads += p.ActiveDownloads
		out.addKept(p)
		out.Plans = append(out.Plans, p)
	}
	return out, nil
}

func (b *BulkRemove) addKept(p RemovePlan) {
	for _, k := range p.Kept {
		r := k.Reason
		if r == "" {
			r = "kept"
		}
		b.Kept[r]++
	}
}

// heldSize adds up the size of the files a plan holds in one query.
func heldSize(ctx context.Context, db database.Querier, held []RemoveFile) int64 {
	if len(held) == 0 {
		return 0
	}
	ids := make([]int64, 0, len(held))
	for _, h := range held {
		ids = append(ids, h.FileID)
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return 0
	}
	var n int64
	_ = db.QueryRowContext(ctx, "SELECT COALESCE(SUM(size), 0) FROM files WHERE id IN (SELECT value FROM json_each(?))", string(raw)).Scan(&n)
	return n
}

// RelinkSuggestion is one copy of a chosen title whose files are missing,
// with the folders it may have been renamed to. Pick is set only when one
// folder holds every missing file and no other copy in the batch wants it.
type RelinkSuggestion struct {
	TitleID   int64             `json:"title_id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	VersionID int64             `json:"version_id"`
	Label     string            `json:"label"`
	Folder    string            `json:"folder"`
	Missing   int               `json:"missing"`
	Folders   []RelinkCandidate `json:"folders"`
	Pick      string            `json:"pick"`
	// Why says why nothing is picked: none (no folder holds its files),
	// some (folders hold only part), several (more than one holds all) or
	// shared (another chosen copy wants the same folder).
	Why string `json:"why,omitempty"`
}

// RelinkSuggest finds, for each chosen title, the copies whose files are
// missing and the folders they may now be in. Every missing file counts,
// so a long show is judged on all of its episodes. Nothing changes.
func (s *Service) RelinkSuggest(ctx context.Context, ids []int64) ([]RelinkSuggestion, int, error) {
	db := s.Store.Read()
	out := []RelinkSuggestion{}
	fine := 0
	dirs := map[string][]os.DirEntry{}
	for _, id := range uniqueIDs(ids) {
		if err := ctx.Err(); err != nil {
			return out, fine, err
		}
		var t mediafiles.Title
		if err := database.Get(ctx, db, "titles", id, &t); err != nil {
			if errors.Is(err, database.ErrNotFound) {
				continue
			}
			return out, fine, err
		}
		if t.State == "removed" {
			continue
		}
		vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? ORDER BY id", t.ID)
		if err != nil {
			return out, fine, err
		}
		hasMissing := false
		for _, v := range vs {
			if v.SharedFolder || v.FolderName == "" {
				continue
			}
			missing, err := mediafiles.VersionAllMissingPaths(ctx, db, v.ID)
			if err != nil {
				return out, fine, err
			}
			if len(missing) == 0 {
				continue
			}
			hasMissing = true
			cands, under, err := s.relinkCandidates(ctx, t, v, missing, dirs)
			if err != nil {
				return out, fine, err
			}
			sg := RelinkSuggestion{TitleID: t.ID, Name: t.Name, Kind: t.Kind, VersionID: v.ID, Label: v.Label, Folder: v.FolderName, Missing: len(missing), Folders: cands}
			full := 0
			for _, c := range cands {
				if under == len(missing) && c.Found == under {
					full++
					if sg.Pick == "" {
						sg.Pick = c.Folder
					}
				}
			}
			switch {
			case full == 1:
			case full > 1:
				sg.Pick, sg.Why = "", "several"
			case len(cands) > 0:
				sg.Why = "some"
			default:
				sg.Why = "none"
			}
			out = append(out, sg)
		}
		if !hasMissing {
			fine++
		}
	}
	// Two copies sure of the same folder: neither is sure.
	wants := map[string]int{}
	key := func(sg RelinkSuggestion) string { return strings.ToLower(sg.Pick) }
	for _, sg := range out {
		if sg.Pick != "" {
			wants[key(sg)]++
		}
	}
	for i, sg := range out {
		if sg.Pick != "" && wants[key(sg)] > 1 {
			out[i].Pick, out[i].Why = "", "shared"
		}
	}
	return out, fine, nil
}

// RelinkChoice points one copy at a folder.
type RelinkChoice struct {
	TitleID   int64  `json:"title_id"`
	VersionID int64  `json:"version_id"`
	Folder    string `json:"folder"`
}

// RelinkResult is how one relink went.
type RelinkResult struct {
	RelinkChoice
	Name  string `json:"name"`
	Found int    `json:"found"`
	Error string `json:"error,omitempty"`
}

// RelinkMany relinks each chosen copy with the same checks as one relink,
// then scans its title again. One that fails leaves the rest going.
func (s *Service) RelinkMany(ctx context.Context, cs []RelinkChoice, by domain.Actor) []RelinkResult {
	out := make([]RelinkResult, 0, len(cs))
	for _, c := range cs {
		r := RelinkResult{RelinkChoice: c}
		var t mediafiles.Title
		if database.Get(ctx, s.Store.Read(), "titles", c.TitleID, &t) == nil {
			r.Name = t.Name
		}
		res, err := s.RelinkFolder(ctx, c.TitleID, c.VersionID, c.Folder, by)
		if err != nil {
			r.Error = err.Error()
			if errors.Is(err, database.ErrNotFound) {
				r.Error = "not in the Library"
			}
		} else {
			r.Found = res.Back + res.Found
		}
		out = append(out, r)
	}
	return out
}

// uniqueIDs keeps the first of each id, in order.
func uniqueIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
