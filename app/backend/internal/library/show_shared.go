package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// storedShowID is the SQL condition for a stored show id: the path is written
// out, not bound, so the index on that path is used. A TMDB id that is a copied
// TVDB or TVmaze id is another show's (mediafiles.Title.TrustedTMDB).
func storedShowID(k string) string {
	q := "json_extract(source_ids, '$." + k + "') = ?"
	if k == "tmdb" {
		q += " AND json_extract(source_ids, '$.tmdb') NOT IN (COALESCE(json_extract(source_ids, '$.tvdb'), ''), COALESCE(json_extract(source_ids, '$.tvmaze'), ''))"
	}
	return q
}

// ShowByIDs finds a show Title sharing any of ids; 0 when there is none.
func ShowByIDs(ctx context.Context, db database.Querier, ids map[string]string) (int64, error) {
	for _, k := range []string{"tvdb", "tmdb", "tvmaze", "imdb"} {
		v := ids[k]
		if v == "" {
			continue
		}
		var id int64
		// k comes only from the list above.
		err := db.QueryRowContext(ctx, "SELECT id FROM titles WHERE kind = 'show' AND state != 'removed' AND "+storedShowID(k), v).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	return 0, nil
}

// ShowOnNeverAdd says whether a show with any of ids is on the Never-add list.
func ShowOnNeverAdd(ctx context.Context, db database.Querier, ids map[string]string) (bool, error) {
	return showOnNeverAdd(ctx, db, ids)
}

func showOnNeverAdd(ctx context.Context, db database.Querier, ids map[string]string) (bool, error) {
	for _, k := range []string{"tvdb", "tmdb", "tvmaze", "imdb"} {
		if ids[k] == "" {
			continue
		}
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM never_add WHERE kind = 'show' AND "+storedShowID(k), ids[k]).Scan(&n); err != nil || n > 0 {
			return n > 0, err
		}
	}
	return false, nil
}

// stepSearchWanted is the chain step that searches everything one title
// still wants (its kept episodes, seasons or albums), the way the missing
// search would, now.
const stepSearchWanted = "search_wanted"

// ScanThenSearch scans the title's folder, then searches all it still
// wants. An approved request for a show or an artist uses it, so what was
// asked for is looked for at once, not at the next missing search.
func (s *Service) ScanThenSearch(ctx context.Context, titleID int64, by domain.Actor) error {
	_, _, err := s.Queue.Enqueue(ctx, KindScanTitle, &domain.Subject{Type: "title", ID: titleID},
		map[string]any{"then": []any{stepSearchWanted}}, "scan_then_search:"+strconv.FormatInt(titleID, 10), by)
	return err
}

// searchWanted queues the missing search for this one title.
func (s *Service) searchWanted(ctx context.Context, titleID int64, by domain.Actor) error {
	_, _, err := s.Queue.Enqueue(ctx, jobs.KindSearchMissing, &domain.Subject{Type: "title", ID: titleID},
		map[string]any{"title_id": titleID}, "search_wanted:"+strconv.FormatInt(titleID, 10), by)
	return err
}

func Deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// mountWarning says a Library folder looks like a dropped mount: it is
// empty, but for the hidden file HolyArrs keeps there, while the Library knows
// files in it. Scanning it would find nothing to adopt.
func MountWarning(ctx context.Context, db Reader, lf mediafiles.LibraryFolder, ents []os.DirEntry) string {
	if slices.ContainsFunc(ents, func(e os.DirEntry) bool { return !importer.IsMarker(e.Name()) }) {
		return ""
	}
	var n int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM files WHERE state = 'present' AND version_id IN (SELECT id FROM versions WHERE library_folder_id = ?)`, lf.ID).Scan(&n)
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("the Library folder is empty while the Library knows %d files in it; is a drive or network share not mounted?", n)
}

// FolderTaken is the title a folder of a Library folder already belongs
// to, comparing names as its filesystem does; 0 when it is free.
func FolderTaken(ctx context.Context, db Reader, lf mediafiles.LibraryFolder, folder string) (int64, error) {
	owners, err := folderOwners(ctx, db, lf.ID, folder)
	if err != nil {
		return 0, err
	}
	fold := FoldsCase(lf.Path)
	for _, o := range owners {
		if sameFolderName(o.Name, folder, fold) {
			return o.TitleID, nil
		}
	}
	return 0, nil
}

// episodeLabel is "S01E02" for a Slot's episode.
func EpisodeLabel(ctx context.Context, db database.Querier, slotID int64) string {
	var se, ep sql.NullInt64
	_ = db.QueryRowContext(ctx, `SELECT json_extract(i.numbers, '$.season'), json_extract(i.numbers, '$.episode') FROM items i
		JOIN slots s ON s.item_id = i.id WHERE s.id = ?`, slotID).Scan(&se, &ep)
	return fmt.Sprintf("S%02dE%02d", se.Int64, ep.Int64)
}

// ValidOrder reports whether o is an episode order HolyArrs follows.
func ValidOrder(o string) bool { return o == OrderAired || o == OrderDaily || o == OrderAbsolute }

// ShowDefaults are the show settings (What to pick).
type ShowDefaults struct {
	SeasonChoice string `json:"season_choice"` // all, future, latest, pilot, none
	NewSeasons   string `json:"new_seasons"`   // all, none
	EpisodeOrder string `json:"episode_order"` // aired, daily, absolute
	Source       string `json:"details_source"`
	KeepSpecials bool   `json:"keep_specials"`
	WaitMinutes  int    `json:"episode_wait_minutes"` // after the air time before an episode is wanted
}

// ReadShowDefaults reads the show settings; unset or odd values take the
// recommended defaults (all seasons, new seasons kept, aired order, TMDB,
// specials off, no wait).
func ReadShowDefaults(ctx context.Context, db database.Lister) (ShowDefaults, error) {
	d := ShowDefaults{SeasonChoice: SeasonsAll, NewSeasons: "all", EpisodeOrder: OrderAired, Source: "tmdb"}
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM settings WHERE grp = 'what_to_pick' AND key IN
		('show_season_choice', 'show_new_seasons', 'show_episode_order', 'show_details_source', 'keep_specials', 'episode_wait_minutes')`)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return d, err
		}
		switch k {
		case "show_season_choice":
			if ValidSeasonChoice(v) {
				d.SeasonChoice = v
			}
		case "show_new_seasons":
			if v == "all" || v == "none" {
				d.NewSeasons = v
			}
		case "show_episode_order":
			if ValidOrder(v) {
				d.EpisodeOrder = v
			}
		case "show_details_source":
			if metadata.ValidShowSource(v) {
				d.Source = v
			}
		case "keep_specials":
			d.KeepSpecials = v == "true"
		case "episode_wait_minutes":
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 10080 {
				d.WaitMinutes = n
			}
		}
	}
	return d, rows.Err()
}

// EpisodeGate says whether an episode that airs at air is out at now,
// counting wait after the air time, and why in one phrase. An episode with
// no air date is never out.
func EpisodeGate(air *time.Time, wait time.Duration, now time.Time) (open bool, reason string) {
	if air == nil {
		return false, "no air date yet"
	}
	from := air.Add(wait)
	if now.Before(from) {
		if wait > 0 {
			return false, fmt.Sprintf("airs %s UTC; wanted from %s UTC", air.UTC().Format("2006-01-02 15:04"), from.UTC().Format("2006-01-02 15:04"))
		}
		return false, "airs " + air.UTC().Format("2006-01-02 15:04") + " UTC"
	}
	return true, "aired " + air.UTC().Format("2006-01-02 15:04") + " UTC"
}

func EqStr(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func EqInt(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func EqTime(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Equal(*b))
}

// Season choices: which seasons are kept up to date when a show is added.
const (
	SeasonsAll    = "all"
	SeasonsFuture = "future"
	SeasonsLatest = "latest"
	SeasonsNone   = "none"
	SeasonsPilot  = "pilot"
	// SeasonsHave is for a show brought in from disk only: future, plus
	// the episodes it has files for stay kept up to date, so they get
	// better copies. Stored on the show as future.
	SeasonsHave = "have"
)

// Episode orders a show can follow.
const (
	OrderAired    = "aired"
	OrderDaily    = "daily"
	OrderAbsolute = "absolute"
)

// Errors about shows.
var (
	ErrBadSeasonChoice = errors.New("seasons must be all, future, latest, pilot or none")
	ErrBadNewSeasons   = errors.New("new_seasons must be all or none")
	ErrBadOrder        = errors.New("episode_order must be aired, daily or absolute")
	ErrBadWait         = errors.New("episode_wait_minutes must be between 0 and 10080")
	ErrBadEpisodeGroup = errors.New("episode_group_id must be one of the show's TMDB episode orders, or empty")
	// ErrEpisodeGroupUnread is TMDB not answering for an episode order.
	ErrEpisodeGroupUnread = errors.New("the TMDB episode order could not be read")
	ErrNotShow            = errors.New("that Title is not a show")
	ErrShowOnly           = errors.New("that choice is for shows only")
	ErrMovieOnly          = errors.New("the Release gate is for movies; shows are searched once each episode has aired")
	ErrNoShowFolder       = errors.New("no show Library folder")
	ErrNotShowFolder      = errors.New("that Library folder is not for shows")
	ErrNoShowSources      = errors.New("show details sources are not set up")
	ErrNoSuchSeason       = errors.New("the show has no such season")
	ErrBadPackWindow      = errors.New("pack_window must be between 0 and 10")
	ErrBadSeasonFolders   = errors.New("season_folders must be on, off or empty")
)

// MaxPackWindow is the most episodes ahead a season pack may fetch.
const MaxPackWindow = 10

// ValidSeasonChoice reports whether c is a season choice.
func ValidSeasonChoice(c string) bool {
	return c == SeasonsAll || c == SeasonsFuture || c == SeasonsLatest || c == SeasonsNone || c == SeasonsPilot
}

// activeStates are Slot states where a Download or File holds the episode.
const HoldingSlots = `file_id IS NOT NULL OR active_download_id IS NOT NULL OR held_release_id IS NOT NULL OR state IN ('searching', 'held', 'chosen', 'downloading', 'stalled', 'importing', 'needs_a_decision', 'in_library', 'better_wanted')`

// AdoptEpisodeFile is a video in a show folder and the episodes its name
// gives; Why says why a file holds no episode (it is left alone).
type AdoptEpisodeFile struct {
	Path     string   `json:"path"` // relative to the Library folder
	Size     int64    `json:"size"`
	Episodes []string `json:"episodes"` // S01E02, ...
	Why      string   `json:"why,omitempty"`
	Keys     [][2]int `json:"-"` // season, episode
	// Check says how the episodes were found: agree (the episode name in
	// the file name, or its running number, agrees with them, the same
	// or close enough to confirm them), number (by the numbers alone),
	// by_name (the numbers give another episode; the name placed it) or
	// disagree (names or running number and numbers do not fit: left
	// alone, or on TheTVDB kept by its numbers when the name is no
	// episode's).
	Check string `json:"check,omitempty"`
}

// StepSearchShow is the chain step after a new show's scan when it was
// added with search when added.
const StepSearchShow = "search_show"

// ShowParts are the show steps the shared title code runs for a show
// Title: refresh, folder adoption, the episode gates, the whole-show
// search and the show Jobs. The shows package fills them in with UseShows.
type ShowParts interface {
	Refresh(ctx context.Context, titleID int64, by domain.Actor, jobID *int64) (RefreshOutcome, error)
	ChangeMatch(ctx context.Context, titleID int64, id string, by domain.Actor) error
	PlanAdopt(ctx context.Context, folderID int64, after string) (AdoptPlan, error)
	AdoptOne(ctx context.Context, lf mediafiles.LibraryFolder, c AdoptChoice, by domain.Actor) (AdoptResult, error)
	RecordFound(ctx context.Context, lf mediafiles.LibraryFolder, v mediafiles.Version, known map[string]bool, by domain.Actor) (int, error)
	OpenEpisodeGates(ctx context.Context) (int, error)
	SearchShow(ctx context.Context, titleID int64, by domain.Actor) error
	RegisterJobs(q *jobs.Queue)
}

// ErrNoShows says the program was built without the shows module.
var ErrNoShows = errors.New("shows are not available")

var newShowParts func(*Service) ShowParts

// UseShows sets how a Service gets its show steps. The shows package calls
// it when it is linked in, so every Service runs show Titles the same way.
func UseShows(f func(*Service) ShowParts) { newShowParts = f }

func (s *Service) showParts() ShowParts {
	if newShowParts == nil {
		return noShows{}
	}
	return newShowParts(s)
}

func (s *Service) openEpisodeGates(ctx context.Context) (int, error) {
	return s.showParts().OpenEpisodeGates(ctx)
}

type noShows struct{}

func (noShows) Refresh(context.Context, int64, domain.Actor, *int64) (RefreshOutcome, error) {
	return RefreshOutcome{}, ErrNoShows
}
func (noShows) ChangeMatch(context.Context, int64, string, domain.Actor) error { return ErrNoShows }
func (noShows) PlanAdopt(context.Context, int64, string) (AdoptPlan, error) {
	return AdoptPlan{}, ErrNoShows
}
func (noShows) AdoptOne(context.Context, mediafiles.LibraryFolder, AdoptChoice, domain.Actor) (AdoptResult, error) {
	return AdoptResult{}, ErrNoShows
}
func (noShows) RecordFound(context.Context, mediafiles.LibraryFolder, mediafiles.Version, map[string]bool, domain.Actor) (int, error) {
	return 0, ErrNoShows
}
func (noShows) OpenEpisodeGates(context.Context) (int, error)         { return 0, nil }
func (noShows) SearchShow(context.Context, int64, domain.Actor) error { return ErrNoShows }
func (noShows) RegisterJobs(*jobs.Queue)                              {}

// EpisodeChecks counts, in a show folder's adopt plan, the files whose
// episode name (or, with none, running number) agrees with the episodes
// their numbers give, and the files whose numbers and episode name do not
// fit, whether the name placed them, TheTVDB's numbers kept them or they
// are left alone. AdoptCandidate.Unknown counts every file left alone.
type EpisodeChecks struct {
	Agree    int `json:"agree,omitempty"`
	Disagree int `json:"disagree,omitempty"`
}
