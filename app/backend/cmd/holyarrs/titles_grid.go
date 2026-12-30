package main

import (
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/discover"
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// gridTitle is one entry of GET /api/v1/titles?grid=1: only the fields the
// Library page draws, sorts and filters by, leaving out title-page details,
// extra names and full request metadata.
type gridTitle struct {
	ID              int64                 `json:"id"`
	Kind            string                `json:"kind"`
	Name            string                `json:"name"`
	Year            *int                  `json:"year,omitempty"`
	Overview        *string               `json:"overview,omitempty"`
	IDs             any                   `json:"ids"`
	KeepUpToDate    bool                  `json:"keep_up_to_date"`
	CinemaDate      *time.Time            `json:"cinema_date,omitempty"`
	DigitalDate     *time.Time            `json:"digital_date,omitempty"`
	PhysicalDate    *time.Time            `json:"physical_date,omitempty"`
	LibraryFolderID int64                 `json:"library_folder_id,omitempty"`
	FolderPath      string                `json:"folder_path,omitempty"`
	PickRulesID     int64                 `json:"pick_rules_id,omitempty"`
	PickRulesName   string                `json:"pick_rules_name,omitempty"`
	Artwork         []string              `json:"artwork"`
	Backdrop        string                `json:"backdrop,omitempty"`
	Logo            string                `json:"logo,omitempty"`
	Genres          []string              `json:"genres"`
	RuntimeMinutes  int                   `json:"runtime_minutes,omitempty"`
	Rating          string                `json:"rating,omitempty"`
	Score           float64               `json:"score,omitempty"`
	Votes           int                   `json:"votes,omitempty"`
	IMDbRating      float64               `json:"imdb_rating,omitempty"`
	IMDbVotes       int                   `json:"imdb_votes,omitempty"`
	RottenTomatoes  *int                  `json:"rotten_tomatoes,omitempty"`
	Metacritic      *int                  `json:"metacritic,omitempty"`
	TraktRating     float64               `json:"trakt_rating,omitempty"`
	TraktVotes      int                   `json:"trakt_votes,omitempty"`
	AddedAt         time.Time             `json:"added_at"`
	SizeBytes       int64                 `json:"size_bytes"`
	Copy            *mediafiles.TitleCopy `json:"copy,omitempty"`
	LastActivity    *time.Time            `json:"last_activity,omitempty"`
	Versions        []gridVersion         `json:"versions"`
	Slots           []gridSlot            `json:"slots"`
	Asks            []gridAsk             `json:"asks,omitempty"`
	Show            *gridShow             `json:"show,omitempty"`
	Artist          *gridArtist           `json:"artist,omitempty"`
	// Resolutions are a show's episode file resolutions, for the Resolution
	// filter (a movie's come from its Slots' files).
	Resolutions []int `json:"resolutions,omitempty"`
	// ExtraCopies is how many extra copies of the title were found on disk,
	// for the Library's "More than one copy" filter.
	ExtraCopies int `json:"extra_copies,omitempty"`
	// FileVersions is how many of a show's Versions have a present episode
	// file, for the same filter (a movie's come from its Slots' files).
	FileVersions int `json:"file_versions,omitempty"`
}

type gridVersion struct {
	ID              int64  `json:"id"`
	Label           string `json:"label"`
	Main            bool   `json:"main"`
	LibraryFolderID int64  `json:"library_folder_id"`
}

type gridSlot struct {
	ID         int64                   `json:"id"`
	VersionID  int64                   `json:"version_id"`
	State      string                  `json:"state"`
	StateLabel string                  `json:"state_label"`
	Reason     string                  `json:"reason,omitempty"`
	Download   *downloads.DownloadView `json:"download,omitempty"`
	File       *gridFile               `json:"file,omitempty"`
	LengthOff  string                  `json:"length_off,omitempty"`
}

// gridFile keeps the fields of a file the Library page reads: its state and
// its quality (the resolution shown beside "In library").
type gridFile struct {
	ID      int64
	State   string
	Quality mediafiles.Quality
}

type gridPerson struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type gridAsk struct {
	TitleID *int64       `json:"title_id,omitempty"`
	State   string       `json:"state"`
	AskedBy gridPerson   `json:"asked_by"`
	People  []gridPerson `json:"people"`
}

type gridShow struct {
	Issues       []shows.StatusIssue `json:"issues,omitempty"`
	EpisodeOrder string              `json:"episode_order,omitempty"`
	NewSeasons   string              `json:"new_seasons"`
	Status       string              `json:"status"`
	Network      string              `json:"network,omitempty"`
	Seasons      []gridSeason        `json:"seasons"`
	Episodes     int                 `json:"episodes"`
	Missing      int                 `json:"missing"`
	Gaps         int                 `json:"gaps,omitempty"`
	NotOutYet    int                 `json:"not_out_yet"`
	InLibrary    int                 `json:"in_library"`
	FileMissing  int                 `json:"file_missing,omitempty"`
	BetterWanted int                 `json:"better_wanted"`
	Downloading  int                 `json:"downloading"`
	Failed       int                 `json:"failed"`
	NextAirDate  *time.Time          `json:"next_air_date,omitempty"`
	SeasonCount  int                 `json:"season_count"`
	LastAirDate  *time.Time          `json:"last_air_date,omitempty"`
}

type gridSeason struct {
	Number       int  `json:"number"`
	KeepUpToDate bool `json:"keep_up_to_date"`
	Aired        int  `json:"aired"`
	Episodes     int  `json:"episodes"`       // with kept, tells a fully ticked season from a partly ticked one
	Kept         int  `json:"kept,omitempty"` // episodes kept up to date on their own, so a show off as a whole reads as partly kept
	Dropped      bool `json:"dropped,omitempty"`
}

type gridArtist struct {
	MBID         string     `json:"mbid"`
	Status       string     `json:"status"`
	Albums       int        `json:"albums"`
	Included     int        `json:"included"`
	Tracks       int        `json:"tracks"`
	InLibrary    int        `json:"in_library"`
	FileMissing  int        `json:"file_missing,omitempty"`
	Missing      int        `json:"missing"`
	NotOutYet    int        `json:"not_out_yet"`
	BetterWanted int        `json:"better_wanted"`
	Downloading  int        `json:"downloading"`
	Failed       int        `json:"failed"`
	NextRelease  *time.Time `json:"next_release,omitempty"`
	LastRelease  *time.Time `json:"last_release,omitempty"`
	Bio          string     `json:"bio,omitempty"`
}

// gridOf cuts a built title view down to its grid entry.
func gridOf(v discover.TitleView) gridTitle {
	artwork := v.Artwork
	if artwork == nil {
		artwork = []string{}
	}
	genres := v.Genres
	if genres == nil {
		genres = []string{}
	}
	g := gridTitle{
		ID:              v.ID,
		Kind:            v.Kind,
		Name:            v.Name,
		Year:            v.Year,
		Overview:        v.Overview,
		IDs:             v.IDs,
		KeepUpToDate:    v.KeepUpToDate,
		CinemaDate:      v.CinemaDate,
		DigitalDate:     v.DigitalDate,
		PhysicalDate:    v.PhysicalDate,
		LibraryFolderID: v.LibraryFolderID,
		FolderPath:      v.FolderPath,
		PickRulesID:     v.PickRulesID,
		PickRulesName:   v.PickRulesName,
		Artwork:         artwork,
		Backdrop:        v.Backdrop,
		Logo:            v.Logo,
		Genres:          genres,
		RuntimeMinutes:  v.RuntimeMinutes,
		Rating:          v.Rating,
		Score:           v.Score,
		Votes:           v.Votes,
		IMDbRating:      v.IMDbRating,
		IMDbVotes:       v.IMDbVotes,
		RottenTomatoes:  v.RottenTomatoes,
		Metacritic:      v.Metacritic,
		TraktRating:     v.TraktRating,
		TraktVotes:      v.TraktVotes,
		AddedAt:         v.AddedAt,
		SizeBytes:       v.SizeBytes,
		Copy:            v.Copy,
		LastActivity:    v.LastActivity,
		Versions:        make([]gridVersion, 0, len(v.Versions)),
		Slots:           make([]gridSlot, 0, len(v.Slots)),
	}
	for _, x := range v.Versions {
		g.Versions = append(g.Versions, gridVersion{ID: x.ID, Label: x.Label, Main: x.Main, LibraryFolderID: x.LibraryFolderID})
	}
	for _, s := range v.Slots {
		o := gridSlot{ID: s.ID, VersionID: s.VersionID, State: s.State, StateLabel: s.StateLabel, Reason: s.Reason, Download: s.Download, LengthOff: s.LengthOff}
		if s.File != nil {
			o.File = &gridFile{ID: s.File.ID, State: s.File.State, Quality: s.File.Quality}
		}
		g.Slots = append(g.Slots, o)
	}
	if len(v.Asks) > 0 {
		g.Asks = make([]gridAsk, 0, len(v.Asks))
		for _, a := range v.Asks {
			people := make([]gridPerson, 0, len(a.People))
			for _, p := range a.People {
				people = append(people, gridPerson{ID: p.ID, Name: p.Name})
			}
			g.Asks = append(g.Asks, gridAsk{
				TitleID: a.TitleID,
				State:   a.State,
				AskedBy: gridPerson{ID: a.AskedBy.ID, Name: a.AskedBy.Name},
				People:  people,
			})
		}
	}
	if v.Show != nil {
		gs := &gridShow{
			Issues:       v.Show.Issues,
			EpisodeOrder: v.Show.EpisodeOrder,
			NewSeasons:   v.Show.NewSeasons,
			Status:       v.Show.Status,
			Network:      v.Show.Network,
			Seasons:      make([]gridSeason, 0, len(v.Show.Seasons)),
			Episodes:     v.Show.Episodes,
			Missing:      v.Show.Missing,
			Gaps:         v.Show.Gaps,
			NotOutYet:    v.Show.NotOutYet,
			InLibrary:    v.Show.InLibrary,
			FileMissing:  v.Show.FileMissing,
			BetterWanted: v.Show.BetterWanted,
			Downloading:  v.Show.Downloading,
			Failed:       v.Show.Failed,
			NextAirDate:  v.Show.NextAirDate,
			SeasonCount:  v.Show.SeasonCount,
			LastAirDate:  v.Show.LastAirDate,
		}
		for _, s := range v.Show.Seasons {
			gs.Seasons = append(gs.Seasons, gridSeason{Number: s.Number, KeepUpToDate: s.KeepUpToDate, Aired: s.Aired, Episodes: s.Episodes, Kept: s.Kept, Dropped: s.Dropped})
		}
		g.Show = gs
	}
	if v.Artist != nil {
		g.Artist = &gridArtist{
			MBID:         v.Artist.MBID,
			Status:       v.Artist.Status,
			Albums:       v.Artist.Albums,
			Included:     v.Artist.Included,
			Tracks:       v.Artist.Tracks,
			InLibrary:    v.Artist.InLibrary,
			FileMissing:  v.Artist.FileMissing,
			Missing:      v.Artist.Missing,
			NotOutYet:    v.Artist.NotOutYet,
			BetterWanted: v.Artist.BetterWanted,
			Downloading:  v.Artist.Downloading,
			Failed:       v.Artist.Failed,
			NextRelease:  v.Artist.NextRelease,
			LastRelease:  v.Artist.LastRelease,
			Bio:          v.Artist.Bio,
		}
	}
	return g
}
