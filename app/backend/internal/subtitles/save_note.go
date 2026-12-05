package subtitles

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

type heldSubtitle struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// saveNote adds the exact held-aside files to the saved subtitle row, so an
// interrupted save can be undone. Notes without them still decode.
type saveNote struct {
	Subtitle
	Held     []heldSubtitle `json:"_held,omitempty"`
	NewProof string         `json:"_new_proof,omitempty"`
}

// writeAt is save at a path relative to the Library folder. A file already at
// rel must belong to old or be one the app saved, and it is held aside.
func (s *Service) writeAt(ctx context.Context, fc *fileCtx, row *Subtitle, text, rel string, old *Subtitle, by domain.Actor) (string, error) {
	return s.writeHeld(ctx, fc, row, text, rel, old, by, nil)
}
