package discover

import (
	"context"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// FileQuality is what one or more of a show's files say for the quality badges.
type FileQuality struct {
	Quality   mediafiles.Quality `json:"Quality"`
	MediaInfo map[string]any     `json:"MediaInfo"`
}

// showFileQualities lists each different quality among the show's files once.
func showFileQualities(ctx context.Context, db database.Lister, titleID int64) ([]FileQuality, error) {
	files, err := mediafiles.EpisodeFilesOfTitle(ctx, db, titleID)
	if err != nil {
		return nil, err
	}
	var out []FileQuality
	seen := map[string]bool{}
	for _, f := range files {
		if f.State == "missing" {
			continue
		}
		mediafiles.NameAudio(&f)
		info := map[string]any{}
		if hdr, ok := f.MediaInfo["hdr"].(string); ok {
			info["hdr"] = hdr
		}
		if subs, ok := f.MediaInfo["subtitle_languages"].([]any); ok && len(subs) > 0 {
			info["subtitle_languages"] = subs[:1]
		}
		q := mediafiles.Quality{Resolution: f.Quality.Resolution, HDR: f.Quality.HDR, Audio: f.Quality.Audio}
		key := fmt.Sprint(q, info["hdr"], info["subtitle_languages"] != nil)
		if !seen[key] {
			seen[key] = true
			out = append(out, FileQuality{Quality: q, MediaInfo: info})
		}
	}
	return out, nil
}
