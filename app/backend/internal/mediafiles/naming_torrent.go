package mediafiles

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"regexp"
	"strconv"
	"strings"
)

// torrentOr is the {release_torrent} value: the name of the download the
// file came in, or the release name when that is not known.
func torrentOr(f NameFacts) string {
	if t := strings.TrimSpace(f.Torrent); t != "" {
		return t
	}
	return f.Release
}

// reSeasonCode finds a season written alone (S01, not S01E03): group 1 is
// what comes before it, group 2 its number, group 3 what follows.
var reSeasonCode = regexp.MustCompile(`(?i)(^|[^a-z0-9])S(\d{1,2})($|[^a-z0-9])`)

// reRangeNext is a second season right after the first: S01-S03, S01.S02.
var reRangeNext = regexp.MustCompile(`(?i)^[ ._-]*S\d`)

// packEpisode adds the episode code to a season pack's name: with season 1
// and code S01E03, "Show.S01.MULTI.1080p-TEAM" becomes
// "Show.S01E03.MULTI.1080p-TEAM". A name that already holds an episode, a
// range of seasons or no code for this season stays as it is.
func packEpisode(name string, season int, code string) string {
	if name == "" || season <= 0 || code == "" {
		return name
	}
	for _, m := range reSeasonCode.FindAllStringSubmatchIndex(name, -1) {
		if n, _ := strconv.Atoi(name[m[4]:m[5]]); n != season {
			continue
		}
		if reRangeNext.MatchString(name[m[5]:]) {
			return name
		}
		return name[:m[3]] + code + name[m[5]:]
	}
	return name
}

// WithTorrent gives f the name of the download its file came in.
func (f NameFacts) WithTorrent(name string) NameFacts {
	f.Torrent = name
	return f
}

// siteless is a release name for a file name: without the site's tag some
// trackers put in front, which names the site, not the release (#1558).
func siteless(name string) string { return releasename.StripSitePrefix(name) }
