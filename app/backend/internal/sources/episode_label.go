package sources

import (
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// episodeLabel names an episode as S01E02 for messages.
func episodeLabel(it mediafiles.Item) string {
	if it.Numbers.Season == nil || it.Numbers.Episode == nil {
		return "an episode"
	}
	return fmt.Sprintf("S%02dE%02d", *it.Numbers.Season, *it.Numbers.Episode)
}
