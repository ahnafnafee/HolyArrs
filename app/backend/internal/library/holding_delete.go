package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// DeleteHeld removes the chosen deleted Files from their holding folders
// for good, before their days are up (Recently deleted, "Delete now").
// A File that is not held any more, or a protected copy, is left alone and
// says why; the rest go, with the subtitles held beside them.
func (s *Service) DeleteHeld(ctx context.Context, ids []int64, by domain.Actor) ([]RestoreResult, error) {
	unlock := s.Store.LockFiles()
	defer unlock()
	var out []RestoreResult
	// One activity line per day folder, like the daily clean, not one per File.
	type dayKey struct {
		lf     int64
		day    string
		folder string
	}
	gone := map[dayKey]int{}
	var order []dayKey
	defer func() {
		for _, k := range order {
			s.Emit(ctx, &domain.Event{Actor: by, Kind: domain.EventHoldingCleaned,
				Summary: fmt.Sprintf("Emptied %d from %s in the holding folder of %s", gone[k], k.day, k.folder),
				Data:    map[string]any{"library_folder_id": k.lf, "day": k.day, "files": gone[k], "by_hand": true}})
		}
	}()
	for _, id := range ids {
		rows, err := s.heldFiles(ctx, id, 0)
		if err != nil {
			return out, err
		}
		if len(rows) == 0 {
			out = append(out, RestoreResult{ID: id, Result: "not in a holding folder"})
			continue
		}
		h := rows[0]
		why, day, err := s.deleteHeldOne(ctx, by, &h)
		if err != nil {
			return out, err
		}
		if why == "" {
			why = "deleted"
			k := dayKey{h.lfID, day, h.Folder}
			if gone[k] == 0 {
				order = append(order, k)
			}
			gone[k]++
		}
		out = append(out, RestoreResult{ID: id, Path: h.Path, Result: why})
	}
	return out, nil
}

// deleteHeldOne removes one held File from the disk and names its day
// folder; a non-empty why says why it stayed.
func (s *Service) deleteHeldOne(ctx context.Context, by domain.Actor, h *heldRow) (why, day string, err error) {
	protected, err := mediafiles.FileProtected(ctx, s.Store.Read(), h.ID)
	if err != nil {
		return "", "", err
	}
	if protected {
		return "a protected copy is kept", "", nil
	}
	day, _, ok := strings.Cut(strings.TrimPrefix(h.HeldPath, importer.HoldingDir+"/"), "/")
	if !ok {
		return "not in a holding folder", "", nil
	}
	prefix := importer.HoldingDir + "/" + day + "/"
	stop := filepath.Join(h.root, importer.HoldingDir, day)
	full := filepath.Join(h.root, filepath.FromSlash(h.HeldPath))
	dir := filepath.Dir(full)
	if !importer.InsideReal(stop, dir) {
		return "not in a holding folder", "", nil // a path or link leading out of the day folder
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return "", "", err
	}
	// The subtitles held with it (its file_held event names them) go too.
	subs := s.Store.HeldSubtitles(ctx, h.ID, h.HeldPath)
	for _, sub := range subs {
		sp := filepath.Join(h.root, filepath.FromSlash(sub))
		if !strings.HasPrefix(sub, prefix) || !filepath.IsLocal(filepath.FromSlash(sub)) || !importer.InsideReal(stop, filepath.Dir(sp)) {
			continue
		}
		if fi, err := os.Lstat(sp); err == nil && fi.Mode().IsRegular() {
			_ = os.Remove(sp)
		}
	}
	if err := s.markHeldGone(ctx, by, h.lfID, h.HeldPath, h.HeldPath); err != nil {
		return "", "", err
	}
	// Remove the folders this left empty, up to the day folder.
	for d := dir; ; d = filepath.Dir(d) {
		if os.Remove(d) != nil || d == stop || len(d) <= len(stop) {
			break
		}
	}
	return "", day, nil
}
