package importer

import "github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

// picture is the frame a file's header gave: its width and height in pixels,
// and the width it is shown at when its pixels are not square.
type picture struct{ w, h, shown int }

func pictureOf(facts map[string]any) picture {
	return picture{w: factInt(facts, "width"), h: factInt(facts, "height"), shown: factInt(facts, "display_width")}
}

// class is the quality class the file is judged and stored by
// (Info.Resolution): sizes between the classes fall to the one below.
func (p picture) class() int {
	return mediafiles.Info{Width: p.w, Height: p.h, DisplayWidth: p.shown}.Resolution()
}

// size is the height the frame really has, to check the size a name claims.
// Unlike class it keeps the sizes between the classes (540p, 1440p, 4320p), so
// an honest 2560x1440 file is not refused for being less than its name says.
// As class does, it counts a cropped frame (1920x800, 3840x1600) by its width
// or its height, and reads the shown width when the pixels are not square.
// The bounds sit below each full frame by about what class allows, so a
// 1920x1080 file never passes for 1440p.
func (p picture) size() int {
	w, h := max(p.w, p.shown), p.h
	switch {
	case w <= 0 && h <= 0:
		return 0
	case w >= 6400 || h >= 4200:
		return 4320
	case w >= 3200 || h >= 2100:
		return 2160
	case w >= 2400 || h >= 1400:
		return 1440
	case w >= 1800 || h >= 1000:
		return 1080
	case w >= 1200 || h >= 700:
		return 720
	case w >= 1000 || h >= 550:
		return 576
	case w >= 900 || h >= 520:
		return 540
	default:
		return 480
	}
}

// squeezed says the frame is shown wider or narrower than it is stored.
func (p picture) squeezed() bool { return p.shown > 0 && p.shown != p.w }
