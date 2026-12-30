package library

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// adoptedFormat is the format word an adopted file's Release name gets: its
// extension, or for a file that may hold either kind (.m4a, .mka, .mp4)
// the codec read from its headers, so an ALAC library is known as lossless.
func adoptedFormat(abs, ext string) string {
	word := strings.ToUpper(strings.TrimPrefix(ext, "."))
	switch ext {
	case ".m4a", ".mka", ".mp4":
		if info, err := mediafiles.Inspect(abs); err == nil && info.AudioWord() != "" {
			return info.AudioWord()
		}
	}
	return word
}

// saveFoundTracks saves found files up to rescanBatch at a time and says how
// many it saved. A batch that fails is saved again file by file, so one bad
// file never takes the ones before it along.
func (s *Service) saveFoundTracks(ctx context.Context, lfID int64, found []*mediafiles.File, by domain.Actor) (int, error) {
	save := func(files []*mediafiles.File) error {
		return s.Store.Write(ctx, func(tx *sql.Tx) error {
			for _, f := range files {
				if _, err := mediafiles.InsertFoundTx(ctx, tx, lfID, f, by); err != nil {
					return err
				}
			}
			return nil
		})
	}
	n := 0
	for batch := range slices.Chunk(found, rescanBatch) {
		if save(batch) == nil {
			n += len(batch)
			continue
		}
		for one := range slices.Chunk(batch, 1) {
			if err := save(one); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
