package library

import domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"

// pickPressing chooses the Pressing whose track count is the number of
// audio files (by the Pressing rule among those), else by the rule alone.
func pickPressing(ps []domain.AlbumPressing, files int, statuses []string, rule string) int {
	var fit []domain.AlbumPressing
	var at []int
	for i, p := range ps {
		if p.TrackCount == files {
			fit, at = append(fit, p), append(at, i)
		}
	}
	if i := ChoosePressing(fit, statuses, rule); i >= 0 {
		return at[i]
	}
	return ChoosePressing(ps, statuses, rule)
}
