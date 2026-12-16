package subtitles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/subtext"
)

// ErrNotBeside means the work needs a subtitle file that exists beside the
// video, and this one does not.
var ErrNotBeside = errors.New("only a subtitle file beside the video can be changed")

func (s *Service) besideRow(ctx context.Context, id int64) (Subtitle, *fileCtx, error) {
	var row Subtitle
	if err := database.Get(ctx, s.Store.Read(), "subtitles", id, &row); err != nil {
		return row, nil, ErrNotFound
	}
	if row.Place != "beside" || row.State != "present" || row.RelativePath == nil {
		return row, nil, ErrNotBeside
	}
	fc, err := s.load(ctx, row.FileID)
	if err == nil && fc.look {
		return row, nil, mediafiles.ErrLookOnly
	}
	return row, fc, err
}

// Sync shifts the timing of a subtitle beside the video, by an offset or a
// list of breaks and a frame-rate fix, and writes it back under the same name
// with the safe write. The previous text moves to the holding folder so it
// can be restored.
func (s *Service) Sync(ctx context.Context, id int64, fix subtext.Fix, by domain.Actor) (Subtitle, error) {
	plan, err := fix.Plan()
	if err != nil {
		return Subtitle{}, err
	}
	row, fc, err := s.besideRow(ctx, id)
	if err != nil {
		return row, err
	}
	if row.Origin == "found" {
		return row, ErrNotOurs
	}
	rel := *row.RelativePath
	full := filepath.Join(fc.lib, filepath.FromSlash(rel))
	if !importer.InsideReal(fc.lib, full) {
		return row, fmt.Errorf("%s is outside the Library folder", rel)
	}
	fi, err := os.Lstat(full)
	if err != nil {
		return row, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > subtext.MaxText {
		return row, errors.New("the subtitle file is not a regular file under 5 MB")
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return row, err
	}
	format := path.Ext(rel)
	if format != "" {
		format = format[1:]
	}
	text, err := subtext.CleanFor(b, format, row.Language)
	if err != nil {
		return row, err
	}
	out, rep, err := subtext.RetimeWith(text, format, fix)
	if err != nil {
		return row, err
	}
	// offset_ms stays the shift at 0, so readers of a single offset keep
	// working; breaks is there only when there is more than one.
	done := map[string]any{"offset_ms": plan[0].OffsetMS, "from_fps": fix.FromFPS, "to_fps": fix.ToFPS}
	summary := fmt.Sprintf("Moved the timing of %s", path.Base(rel))
	if len(plan) > 1 {
		done["breaks"] = rep.Breaks
		// plan[0] is the shift from the start, not a break.
		summary += " at " + plural(len(plan)-1, "break")
		if n := rep.Dropped(); n > 0 {
			summary += ", leaving out " + plural(n, "line") + " the video does not have"
		}
	}
	nr := row
	nr.ID = 0
	nr.Sync = map[string]any{"from_subtitle_id": row.ID}
	maps.Copy(nr.Sync, done)
	// original is where the text from before waits, so UndoSync can put it back.
	if _, err := s.writeHeld(ctx, fc, &nr, out, rel, &row, by, func(held []heldSubtitle) {
		for _, h := range held {
			if filepath.Clean(h.From) == filepath.Clean(full) {
				nr.Sync["original"] = libRel(fc.lib, h.To)
			}
		}
	}); err != nil {
		return row, err
	}
	titleID, slotID := fc.title.ID, fc.file.SlotIDs[0]
	data := map[string]any{"file_id": row.FileID, "subtitle_id": nr.ID, "language": row.Language, "path": rel}
	maps.Copy(data, done)
	if o, ok := nr.Sync["original"]; ok {
		data["original"] = o
	}
	s.event(ctx, &domain.Event{Actor: by, Kind: EventSynced, TitleID: &titleID, SlotID: &slotID,
		Summary:  summary,
		Data:     data,
		GroupKey: "subtitles:" + itoa(row.FileID)})
	return nr, nil
}

// ErrNoUndo means a subtitle has no Sync fix that can be undone: it was not
// synced, or the text from before was emptied from the holding folder.
var ErrNoUndo = errors.New("there is no Sync fix to undo for this subtitle")

// UndoSync puts back the text a Sync fix replaced, from the holding folder,
// under the same name. The synced text is held aside in its place, so the
// undo loses nothing, and the row before the fix comes back with its own
// sync, so an earlier fix can be undone in turn.
func (s *Service) UndoSync(ctx context.Context, id int64, by domain.Actor) (Subtitle, error) {
	row, fc, err := s.besideRow(ctx, id)
	if err != nil {
		return row, err
	}
	orig, _ := row.Sync["original"].(string)
	var fromID int64
	switch v := row.Sync["from_subtitle_id"].(type) {
	case float64:
		fromID = int64(v)
	case int64:
		fromID = v
	}
	if orig == "" || fromID <= 0 {
		return row, ErrNoUndo
	}
	held := filepath.Join(fc.lib, filepath.FromSlash(orig))
	holding := filepath.Join(fc.lib, importer.HoldingDir)
	if !strings.HasPrefix(filepath.Clean(held), holding+string(filepath.Separator)) || !importer.InsideReal(holding, filepath.Dir(held)) {
		return row, ErrNoUndo
	}
	fi, err := os.Lstat(held)
	if errors.Is(err, os.ErrNotExist) {
		return row, fmt.Errorf("%w: the subtitle from before it is no longer in the holding folder", ErrNoUndo)
	}
	if err != nil {
		return row, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > subtext.MaxText {
		return row, errors.New("the held subtitle is not a regular file under 5 MB")
	}
	b, err := os.ReadFile(held)
	if err != nil {
		return row, err
	}
	// The row from before the fix, as it was; the file keeps its current name.
	var prev Subtitle
	if err := database.Get(ctx, s.Store.Read(), "subtitles", fromID, &prev); err != nil || prev.FileID != row.FileID {
		prev = row
		prev.Sync = nil
	}
	nr := prev
	nr.ID = 0
	nr.Place, nr.State = "beside", "present"
	rel := *row.RelativePath
	var movedTo string
	full := filepath.Join(fc.lib, filepath.FromSlash(rel))
	if _, err := s.writeHeld(ctx, fc, &nr, string(b), rel, &row, by, func(hs []heldSubtitle) {
		for _, h := range hs {
			if filepath.Clean(h.From) == filepath.Clean(full) {
				movedTo = libRel(fc.lib, h.To)
			}
		}
	}); err != nil {
		return row, err
	}
	// It is back in place; the copy in the holding folder is no longer needed.
	_ = os.Remove(held)
	titleID, slotID := fc.title.ID, fc.file.SlotIDs[0]
	data := map[string]any{"file_id": row.FileID, "subtitle_id": nr.ID, "undone_subtitle_id": row.ID, "language": row.Language, "path": rel}
	for _, k := range []string{"offset_ms", "from_fps", "to_fps", "breaks"} {
		if v, ok := row.Sync[k]; ok {
			data[k] = v
		}
	}
	if movedTo != "" {
		data["moved_to"] = movedTo
	}
	s.event(ctx, &domain.Event{Actor: by, Kind: EventSyncUndone, TitleID: &titleID, SlotID: &slotID,
		Summary:  fmt.Sprintf("Put back the timing of %s from before the Sync fix", path.Base(rel)),
		Data:     data,
		GroupKey: "subtitles:" + itoa(row.FileID)})
	return nr, nil
}

// plural is n and the noun, with an s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(int64(n)) + " " + noun + "s"
}

// TurnDown moves a fetched subtitle to the holding folder and blocks that
// site's subtitle for this File from now on. A fresh search runs next.
func (s *Service) TurnDown(ctx context.Context, id int64, reason string, by domain.Actor) error {
	row, fc, err := s.besideRow(ctx, id)
	if err != nil {
		return err
	}
	if row.SiteName == nil || row.SiteKey == nil {
		return errors.New("only a subtitle HolyArrs fetched from a site can be turned down")
	}
	if len(reason) > 500 {
		reason = reason[:500]
	}
	to, err := importer.HoldPath(fc.lib, *row.RelativePath, now())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o777); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(fc.lib, filepath.FromSlash(*row.RelativePath)), to); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = s.Store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE subtitles SET state = 'replaced', updated_at = ? WHERE id = ?", database.FormatTime(now()), row.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO subtitle_turned_down (created_at, created_by, updated_at, updated_by, file_id, site_name, site_key, reason)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (file_id, site_name, site_key) DO NOTHING`,
			database.FormatTime(now()), actorJSON(by), database.FormatTime(now()), actorJSON(by), row.FileID, *row.SiteName, *row.SiteKey, reason)
		return err
	})
	if err != nil {
		return err
	}
	titleID, slotID := fc.title.ID, fc.file.SlotIDs[0]
	s.event(ctx, &domain.Event{Actor: by, Kind: EventTurnedDown, TitleID: &titleID, SlotID: &slotID,
		Summary: fmt.Sprintf("Turned down %s from %s", path.Base(*row.RelativePath), *row.SiteName),
		Data:    map[string]any{"file_id": row.FileID, "site": *row.SiteName, "reason": reason, "moved_to": libRel(fc.lib, to)}, GroupKey: "subtitles:" + itoa(row.FileID)})
	if s.Enqueue != nil {
		_ = s.Queue(ctx, row.FileID, nil)
	}
	return nil
}

// Choose saves the candidate a person picked from a shown search. Any score
// is accepted, since the pass mark only guards searches that run alone. It
// replaces a subtitle the app saved earlier for that language. A plugin
// site's subtitle is made in a Job of its own, which may take an hour: the
// path is then empty.
func (s *Service) Choose(ctx context.Context, fileID int64, siteName, key string, by domain.Actor) (string, error) {
	res, err := s.Search(ctx, fileID, SearchOptions{Show: true}, by)
	if err != nil {
		return "", err
	}
	fc, err := s.load(ctx, fileID)
	if err != nil {
		return "", err
	}
	if fc.look {
		return "", mediafiles.ErrLookOnly
	}
	rows, err := Sites(ctx, s.Store.Read())
	if err != nil {
		return "", err
	}
	set := ReadSettings(ctx, s.Store.Read())
	for _, o := range res.Outcomes {
		for _, c := range o.Choices {
			if c.Site != siteName || c.Key != key {
				continue
			}
			if c.Score.Refused != "" {
				return "", fmt.Errorf("that subtitle cannot be used: %s", c.Score.Refused)
			}
			for _, r := range rows {
				if r.Name != siteName {
					continue
				}
				if r.Kind == "plugin" {
					return "", s.QueueMake(ctx, fileID, makeRequest(o.Want, c, r, true))
				}
				t := target{want: o.Want, beat: -1, old: s.savedFor(ctx, fileID, o.Want)}
				p, err := s.fetchAndSave(ctx, fc, t, c, r, set, by)
				if err != nil {
					return "", err
				}
				s.markByHand(ctx, fileID, p)
				out := Outcome{Want: o.Want, Result: "saved", Path: p, Score: c.Score.Total, Site: c.Site}
				s.afterTarget(ctx, fc, t, &out, time.Time{}, set, by)
				return p, nil
			}
		}
	}
	return "", ErrNotFound
}
