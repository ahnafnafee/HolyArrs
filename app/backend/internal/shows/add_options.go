package shows

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"time"
)

// ShowAddOptions are the choices made when adding a show. Empty values take
// the show settings: the first show Library folder, its default Pick rules
// (else Standard), kept up to date.
type ShowAddOptions struct {
	LibraryFolderID int64  `json:"library_folder_id"`
	PickRulesID     int64  `json:"pick_rules_id"`
	KeepUpToDate    *bool  `json:"keep_up_to_date"`
	Seasons         string `json:"seasons"` // all, future, latest, pilot, none
	// KeepHave keeps the adopted episodes up to date as well (import's
	// "Episodes I have, plus what airs from now on").
	KeepHave     bool   `json:"-"`
	NewSeasons   string `json:"new_seasons"`    // all, none
	EpisodeOrder string `json:"episode_order"`  // aired, daily, absolute
	Source       string `json:"details_source"` // tmdb, tvmaze, tvdb
	// SeasonFolders is the show's own season folder choice: on, off, or
	// "" to follow the naming setting. An adopted folder left at "" takes
	// the layout found on disk when it is clear.
	SeasonFolders string `json:"season_folders"`
	// SearchOnAdd searches the whole show after the folder scan, the same
	// search POST /titles/{id}/search starts for a show.
	SearchOnAdd bool `json:"search_on_add"`
	// Copies replaces the Movies and TV defaults when MoreVersions is nil.
	Copies *library.Copies `json:"-"`
	// MoreVersions are extra wanted copies (for example 4K) next to the main one.
	MoreVersions []library.VersionInput `json:"more_versions"`
	// Tags go onto the show next to its Library folder's tags for new titles.
	Tags []string `json:"tags"`
	// MainFourK adds the main copy as the 4K copy, labelled 4K (a 4K ask).
	MainFourK bool `json:"-"`
	// UpgradeOverServer adds a show a media server holds to get better
	// copies: only the server's episodes below good enough are kept up to
	// date, and only a Release better than the server's copy is taken.
	UpgradeOverServer bool `json:"upgrade_over_server"`
	// MainLine and MainLabel: as library.AddOptions.
	MainLine, MainLabel string `json:"-"`
	// WhyAdded records why the show was added (by_hand when empty).
	WhyAdded string `json:"-"`
	// ListName is the Outside list that added the show, kept in its History line.
	ListName string `json:"-"`
	// Adopt keeps a show folder found on disk as it is, with its files.
	Adopt *ShowAdoption `json:"-"`
	// SeasonsDiffer: the old app numbers this show's seasons differently.
	// The show is not kept up to date, and no file in its folder is ever
	// put on an episode by the numbers in its name.
	SeasonsDiffer bool `json:"-"`
	// SeasonNumbers, when not nil, are exactly the seasons kept up to
	// date (Seasons is then none): the arr API's per-season choice.
	SeasonNumbers []int `json:"-"`
	// FirstSeason keeps only the show's first season up to date: season 1,
	// else the lowest numbered season after it, else Specials.
	FirstSeason bool `json:"-"`
	// Specials, when set, says whether Specials start kept up to date with
	// the other seasons, in place of the keep_specials default.
	Specials *bool `json:"-"`
	// KeepEpisode, when set, narrows the episodes that start kept up to
	// date: one it says no to starts not kept, in the same write as the add,
	// so the scan and search after it never see it kept. The arr API uses it
	// for the old apps' episode choices (the first episode only, recent
	// episodes).
	KeepEpisode func(season, episode int, aired *time.Time) bool `json:"-"`
}

// mostlyFourK says most of the episode files found for a show are 4K, so the
// folder is its 4K copy.
func mostlyFourK(a *ShowAdoption) bool {
	if a == nil {
		return false
	}
	n := 0
	for _, facts := range a.inspected {
		if facts["resolution"] == "2160p" {
			n++
		}
	}
	return n*2 > len(a.inspected)
}
