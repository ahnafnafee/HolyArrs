package shows

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Info is what a show's page needs besides the shared Title fields.
type Info struct {
	Issues        []StatusIssue   `json:"issues,omitempty"`
	DetailsSource string          `json:"details_source"`
	EpisodeOrder  string          `json:"episode_order"`
	SeasonChoice  string          `json:"season_choice,omitempty"`
	NewSeasons    string          `json:"new_seasons"`
	PackWindow    int             `json:"pack_window"`
	Status        string          `json:"status"`
	Network       string          `json:"network,omitempty"`
	AirTime       string          `json:"air_time,omitempty"`
	TimeZone      string          `json:"time_zone,omitempty"`
	Seasons       []SeasonSummary `json:"seasons"`
	Episodes      int             `json:"episodes"`
	Missing       int             `json:"missing"`
	Gaps          int             `json:"gaps"` // as a season's, specials only when kept
	NotOutYet     int             `json:"not_out_yet"`
	InLibrary     int             `json:"in_library"`
	FileMissing   int             `json:"file_missing,omitempty"` // episodes whose file is recorded as missing
	BetterWanted  int             `json:"better_wanted"`
	Downloading   int             `json:"downloading"`
	Failed        int             `json:"failed"`
	NextAirDate   *time.Time      `json:"next_air_date,omitempty"`
	// SeasonCount counts numbered seasons (specials left out); LastAirDate
	// is the most recent episode that has aired.
	SeasonCount int        `json:"season_count"`
	LastAirDate *time.Time `json:"last_air_date,omitempty"`
	// EpisodeGroup is the TMDB episode order the show follows; nil: TMDB's own.
	EpisodeGroup *EpisodeGroupRef `json:"episode_group"`
	// SeasonFolders is the show's own season folder choice (on, off, ""
	// follows the naming setting); NamingSeasonFolders is that setting and
	// SeasonFolderName the name season 1's folder gets, for the example.
	SeasonFolders       string `json:"season_folders"`
	NamingSeasonFolders bool   `json:"naming_season_folders"`
	SeasonFolderName    string `json:"season_folder_name"`
}

// EpisodeGroupRef names a show's chosen TMDB episode order. Name is ""
// and Type 0 while TMDB cannot be read.
type EpisodeGroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type int    `json:"type"`
}

// NameEpisodeGroup fills in the name and type of the show's chosen
// episode order from TMDB's list; best effort.
func NameEpisodeGroup(ctx context.Context, src metadata.EpisodeGroupSource, t mediafiles.Title, si *Info) {
	if si == nil || si.EpisodeGroup == nil || src == nil || t.TrustedTMDB() == "" {
		return
	}
	gs, err := src.EpisodeGroups(ctx, t.TrustedTMDB())
	if err != nil {
		return
	}
	for _, g := range gs {
		if g.ID == si.EpisodeGroup.ID {
			si.EpisodeGroup.Name, si.EpisodeGroup.Type = g.Name, g.Type
		}
	}
}

// InfoOf builds a show's Info from its seasons and episodes. It shares
// InfosOf's code so the title page and the Library list always agree.
func InfoOf(ctx context.Context, db database.Lister, t mediafiles.Title) (*Info, error) {
	infos, err := InfosOf(ctx, db, []mediafiles.Title{t})
	if err != nil {
		return nil, err
	}
	return infos[t.ID], nil
}

func strOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// LastAired is the newest air date of a show's episodes on or before now;
// nil when nothing has aired yet.
func LastAired(ctx context.Context, db database.Lister, titleID int64, now time.Time) (*time.Time, error) {
	// Stored times share one fixed-width UTC layout, so SQLite can pick the
	// newest aired one instead of the server parsing every episode.
	rows, err := db.QueryContext(ctx, `SELECT max(air_date) FROM items WHERE title_id = ? AND kind = 'episode' AND air_date IS NOT NULL AND air_date <= ?`, titleID, database.FormatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var last *time.Time
	for rows.Next() {
		var air sql.NullString
		if err := rows.Scan(&air); err != nil {
			return nil, err
		}
		at, err := time.Parse(database.TimeLayout, air.String)
		if err != nil || at.After(now) {
			continue
		}
		if last == nil || at.After(*last) {
			a := at
			last = &a
		}
	}
	return last, rows.Err()
}

// SeasonSummary is one season of a show with its episode counts.
type SeasonSummary struct {
	Issues       []StatusIssue `json:"-"`
	Number       int           `json:"number"`
	Name         string        `json:"name"`
	KeepUpToDate bool          `json:"keep_up_to_date"`
	Episodes     int           `json:"episodes"`
	Aired        int           `json:"aired"`
	InLibrary    int           `json:"in_library"`             // episodes with a file in either library folder
	FileMissing  int           `json:"file_missing,omitempty"` // episodes whose file is recorded as missing
	// FileMissingKept counts those kept up to date: what a season search looks for.
	FileMissingKept int        `json:"file_missing_kept,omitempty"`
	Missing         int        `json:"missing"`       // aired, kept up to date, no file yet
	Gaps            int        `json:"-"`             // aired, no file, kept up to date or not
	BetterWanted    int        `json:"better_wanted"` // in the Library, a better copy is sought
	NotOutYet       int        `json:"not_out_yet"`
	Kept            int        `json:"kept"`          // episodes whose own Keep up to date switch is on
	Off             int        `json:"off,omitempty"` // no file, and its own switch is off
	Downloading     int        `json:"downloading"`   // a Downloader took a copy (downloading, stalled, importing)
	Failed          int        `json:"failed"`        // the download failed or its import needs a decision
	NextAirDate     *time.Time `json:"next_air_date,omitempty"`
	NextAirDay      string     `json:"next_air_day,omitempty"` // the show's own air day of that episode
	Dropped         bool       `json:"dropped,omitempty"`
	// ByVersion has each Version's own counts, keyed by Version id; only for a show with more than one.
	ByVersion map[int64]VersionCounts `json:"by_version,omitempty"`

	OtherNames []mediafiles.SeasonWord `json:"other_names,omitempty"` // names a person says Releases give it
}

// VersionCounts are one Version's counts for a season, as the main Version's are above.
type VersionCounts struct {
	InLibrary       int `json:"in_library"`
	FileMissing     int `json:"file_missing"`
	FileMissingKept int `json:"file_missing_kept"`
	Missing         int `json:"missing"`
	BetterWanted    int `json:"better_wanted"`
	Downloading     int `json:"downloading"`
	Failed          int `json:"failed"`
}

// Seasons summarises a show's episodes and counts copies in a second library
// folder when there is no primary copy.
func Seasons(ctx context.Context, db database.Lister, titleID int64, now time.Time) ([]SeasonSummary, error) {
	out, _, err := mainSeasons(ctx, db, titleID, now)
	return out, err
}

// AddVersionCounts adds each Version's counts to the seasons of a show with
// more than one Version, so its page can show the counts of the Version
// picked. Only the title page asks: Library lists keep their one query.
// Seasons are numbered as the episode list numbers them (the episode order's
// own numbers when one is chosen).
func AddVersionCounts(ctx context.Context, db database.Lister, t mediafiles.Title, out []SeasonSummary, now time.Time) error {
	if len(out) == 0 {
		return nil
	}
	titleID := t.ID
	// Each episode goes to the season the main counts put it in: its season's
	// number, or with an episode order its number there (specials stay 0, an
	// episode outside the order is left out). Every Version is counted for
	// every episode, so one without a slot counts as missing, as the main one does.
	season := "p.number"
	if t.EpisodeGroupID != nil && *t.EpisodeGroupID != "" {
		season = "CASE WHEN json_extract(i.numbers, '$.alt_season') > 0 THEN json_extract(i.numbers, '$.alt_season') WHEN p.number = 0 THEN 0 END"
	}
	rows, err := db.QueryContext(ctx, `SELECT `+season+`, v.id, i.air_date, COALESCE(i.air_day, ''), i.keep_up_to_date, COALESCE(s.state, ''), COALESCE((SELECT f.state = 'present' FROM files f WHERE f.id = s.file_id), 0),
		COALESCE((SELECT f.state = 'missing' FROM files f WHERE f.id = s.file_id), 0)
		FROM items i JOIN parts p ON p.id = i.part_id AND p.kind = 'season'
		JOIN versions v ON v.title_id = i.title_id
		LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = v.id
		WHERE i.title_id = ? AND i.kind = 'episode' AND (SELECT count(*) FROM versions WHERE title_id = ?) > 1`, titleID, titleID)
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[int]int{}
	for i := range out {
		index[out[i].Number] = i
	}
	tallies := map[[2]int64]*SeasonSummary{}
	for rows.Next() {
		var n sql.NullInt64
		var ver int64
		var air sql.NullString
		var day, state string
		var keep, hasFile, gone bool
		if err := rows.Scan(&n, &ver, &air, &day, &keep, &state, &hasFile, &gone); err != nil {
			return err
		}
		idx, ok := index[int(n.Int64)]
		if !n.Valid || !ok {
			continue
		}
		k := [2]int64{int64(idx), ver}
		if tallies[k] == nil {
			tallies[k] = &SeasonSummary{}
		}
		tallies[k].tally(air, day, keep, state, hasFile, now)
		tallies[k].countGone(gone, keep, state)
	}
	for k, t := range tallies {
		ss := &out[k[0]]
		if ss.ByVersion == nil {
			ss.ByVersion = map[int64]VersionCounts{}
		}
		ss.ByVersion[k[1]] = VersionCounts{InLibrary: t.InLibrary, FileMissing: t.FileMissing, FileMissingKept: t.FileMissingKept, Missing: t.Missing, BetterWanted: t.BetterWanted, Downloading: t.Downloading, Failed: t.Failed}
	}
	return rows.Err()
}

// mainSeasons counts each season from the main Version's Slots.
func mainSeasons(ctx context.Context, db database.Lister, titleID int64, now time.Time) ([]SeasonSummary, bool, error) {
	parts, err := database.Select[mediafiles.Part](ctx, db, "parts", "title_id = ? AND kind = 'season' ORDER BY number", titleID)
	if err != nil {
		return nil, false, err
	}
	out := make([]SeasonSummary, 0, len(parts))
	index := map[int64]int{}
	for i, p := range parts {
		out = append(out, SeasonSummary{Number: library.Deref(p.Number), Name: p.Name, OtherNames: p.OtherNames, KeepUpToDate: p.KeepUpToDate, Dropped: p.DroppedAt != nil})
		index[p.ID] = i
	}
	if len(parts) == 0 {
		return out, false, nil
	}
	if grouped, err := library.HasEpisodeGroup(ctx, db, titleID); err != nil || grouped {
		if err != nil {
			return nil, false, err
		}
		out, err := groupSeasons(ctx, db, titleID, now, parts)
		return out, true, err
	}
	// One query for every season of the show instead of one per season. The
	// main Version is looked up once (by the show's id), not once per episode.
	rows, err := db.QueryContext(ctx, `SELECT i.part_id, i.air_date, COALESCE(i.air_day, ''), i.keep_up_to_date, CASE WHEN `+mediafiles.ShowOtherFolderFileSQL+` IS NOT NULL THEN 'in_library' ELSE COALESCE(s.state, '') END, COALESCE((SELECT f.state = 'present' FROM files f WHERE f.id = s.file_id), 0) OR `+mediafiles.ShowOtherFolderFileSQL+` IS NOT NULL, COALESCE(s.last_reason, ''),
		COALESCE((SELECT f.state = 'missing' FROM files f WHERE f.id = s.file_id), 0) AND `+mediafiles.ShowOtherFolderFileSQL+` IS NULL FROM items i
		LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = (SELECT id FROM versions WHERE title_id = ? ORDER BY is_main DESC, id LIMIT 1)
		WHERE i.part_id IN (SELECT id FROM parts WHERE title_id = ? AND kind = 'season')`, titleID, titleID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var part int64
		var air sql.NullString
		var day string
		var keep bool
		var state, reason string
		var hasFile, gone bool
		if err := rows.Scan(&part, &air, &day, &keep, &state, &hasFile, &reason, &gone); err != nil {
			return nil, false, err
		}
		idx, ok := index[part]
		if !ok {
			continue
		}
		out[idx].tally(air, day, keep, state, hasFile, now)
		out[idx].countGone(gone, keep, state)
		out[idx].Issues = addStatusIssue(out[idx].Issues, state, reason)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// countGone counts an episode whose file is recorded as missing. The other
// counts stay as they are: only the pages read this one.
func (ss *SeasonSummary) countGone(gone, keep bool, state string) {
	// One whose new copy is on its way, or failed, is counted as that.
	if st := mediafiles.SlotState(state); gone && (st == mediafiles.SlotInLibrary || st == mediafiles.SlotBetterWanted) {
		ss.FileMissing++
		if keep {
			ss.FileMissingKept++
		}
	}
}

// tally counts one episode of a season: its air date, its Keep up to date
// switch, the main Version's Slot state and whether the Slot holds a File.
// An episode with a File is in the Library whatever its state or air time
// says (a search or a better copy on the way, an air time later today).
func (ss *SeasonSummary) tally(air sql.NullString, day string, keep bool, state string, hasFile bool, now time.Time) {
	ss.Episodes++
	if keep {
		ss.Kept++
	} else if !hasFile {
		ss.Off++
	}
	aired := false
	if air.Valid {
		if at, err := time.Parse(database.TimeLayout, air.String); err == nil {
			if !at.After(now) {
				aired = true
				ss.Aired++
			} else if ss.NextAirDate == nil || at.Before(*ss.NextAirDate) {
				a := at
				ss.NextAirDate, ss.NextAirDay = &a, day
			}
		}
	}
	st := mediafiles.SlotState(state)
	if aired && !hasFile {
		switch st {
		case mediafiles.SlotWanted, mediafiles.SlotSearching, mediafiles.SlotHeld, mediafiles.SlotChosen,
			mediafiles.SlotDownloading, mediafiles.SlotStalled, mediafiles.SlotImporting, mediafiles.SlotFailed,
			mediafiles.SlotNeedsADecision, mediafiles.SlotRejected:
			// The same states the episode list shows under Missing, so the count and the list agree.
			ss.Gaps++
		}
	}
	if hasFile && st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
		ss.InLibrary++
		switch st {
		case mediafiles.SlotNotOutYet, mediafiles.SlotWanted, mediafiles.SlotChosen:
			return
		}
	}
	switch st {
	case mediafiles.SlotInLibrary:
		// A file marked missing is not on disk, whatever the Slot says.
		if hasFile {
			ss.InLibrary++
		}
	case mediafiles.SlotBetterWanted:
		if hasFile {
			ss.InLibrary++
		}
		ss.BetterWanted++
	case mediafiles.SlotNotOutYet:
		ss.NotOutYet++
	case mediafiles.SlotDownloading, mediafiles.SlotStalled, mediafiles.SlotImporting:
		// Only a copy a Downloader took counts as on the way. A chosen Release not
		// yet confirmed by a Downloader still counts as missing.
		ss.Downloading++
	case mediafiles.SlotFailed, mediafiles.SlotNeedsADecision:
		ss.Failed++
	case mediafiles.SlotWanted, mediafiles.SlotChosen:
		// Missing means aired and still without a file, as in Sonarr; a
		// wanted episode whose air time has not passed is not out yet.
		switch {
		case !aired:
			ss.NotOutYet++
		case keep:
			ss.Missing++
		}
	}
}
