package shows

import "github.com/HolyArrs/holyarrs/app/backend/internal/downloads"

type downloadsLineT = downloads.EpisodeLine

func downloadsLine(s, e int, name string) downloads.EpisodeLine {
	return downloads.EpisodeLine{Season: s, Episode: e, Name: name}
}
