package library

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// filePressing is the index of the Pressing an album's files name in
// their tags, or -1. First the release id held by more than half of the
// files; else, when more than half carry recording ids, the Pressing that
// holds all of those recordings, the one with the track count nearest the
// file count winning (a regular edition over its deluxe).
func filePressing(ps []domain.AlbumPressing, abs []string) int {
	release := map[string]int{}
	recs := map[string]bool{}
	tagged := 0
	for _, p := range abs {
		tg, err := importer.ReadFileTags(p)
		if err != nil {
			continue
		}
		if tg.ReleaseID != "" {
			release[strings.ToLower(tg.ReleaseID)]++
		}
		if tg.RecordingID != "" {
			recs[strings.ToLower(tg.RecordingID)] = true
			tagged++
		}
	}
	for id, n := range release {
		if n*2 > len(abs) {
			return pressingByID(ps, id)
		}
	}
	if tagged*2 <= len(abs) {
		return -1
	}
	best, gap := -1, 0
	for i, p := range ps {
		has := map[string]bool{}
		for _, tr := range p.Tracks {
			has[strings.ToLower(tr.RecordingID)] = true
		}
		all := true
		for r := range recs {
			if !has[r] {
				all = false
				break
			}
		}
		if !all {
			continue
		}
		d := p.TrackCount - len(abs)
		if d < 0 {
			d = -d
		}
		if best < 0 || d < gap {
			best, gap = i, d
		}
	}
	return best
}

// pressingByID is the index of the Pressing with that MusicBrainz release
// id, or -1.
func pressingByID(ps []domain.AlbumPressing, id string) int {
	if id == "" {
		return -1
	}
	for i, p := range ps {
		if strings.EqualFold(p.MBID, id) {
			return i
		}
	}
	return -1
}

// chosenByPerson says one of the Pressings was picked by hand.
func chosenByPerson(ps []domain.AlbumPressing) bool {
	for _, p := range ps {
		if p.Chosen && p.ChosenBy == "person" {
			return true
		}
	}
	return false
}

// followFilePressing switches an album to the Pressing its files' tags
// name (see filePressing) and says whether they named one. A Pressing
// picked by hand stays. The choice is stored as automatic and kept across
// refreshes like any chosen Pressing.
func (s *Service) followFilePressing(ctx context.Context, partID int64, ps []domain.AlbumPressing, abs []string, by domain.Actor) (bool, error) {
	i := filePressing(ps, abs)
	if i < 0 || ps[i].Chosen || chosenByPerson(ps) {
		return i >= 0, nil
	}
	return true, s.Store.Write(ctx, func(tx *sql.Tx) error {
		var p mediafiles.Part
		if err := database.Get(ctx, tx, "parts", partID, &p); err != nil {
			return err
		}
		return s.choosePressingTx(ctx, tx, p, ps[i], "auto", by)
	})
}

// albumFilePaths are the absolute paths of an album folder's files.
func albumFilePaths(lib string, files []AdoptVideo) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = filepath.Join(lib, filepath.FromSlash(f.Path))
	}
	return out
}

// followFoundPressings does followFilePressing for each album folder
// holding found files, before they are matched to tracks. Every audio file
// of the folder counts, linked or not, so a few stray files never move an
// album its other files hold.
func (s *Service) followFoundPressings(ctx context.Context, lf mediafiles.LibraryFolder, v mediafiles.Version, files []importer.FoundMusicFile, by domain.Actor) error {
	dirs := map[int64]string{}
	root := filepath.Join(lf.Path, filepath.FromSlash(v.FolderName))
	for _, f := range files {
		if f.FolderPartID == 0 {
			continue
		}
		rel, err := filepath.Rel(root, f.Path)
		if err != nil {
			continue
		}
		top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		dirs[f.FolderPartID] = v.FolderName + "/" + top
	}
	for partID, dir := range dirs {
		ps, err := database.Select[domain.AlbumPressing](ctx, s.Store.Read(), "pressings", "part_id = ? AND dropped_at IS NULL ORDER BY id", partID)
		if err != nil {
			return err
		}
		if _, err := s.followFilePressing(ctx, partID, ps, albumFilePaths(lf.Path, listAudio(lf.Path, dir, maxArtistFiles)), by); err != nil {
			return err
		}
	}
	return nil
}
