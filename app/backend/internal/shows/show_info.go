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
	NotOutYet     int             `json:"not_out_yet"`
	InLibrary     int             `json:"in_library"`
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

// InfoOf builds a show's Info from its seasons and episodes.
func InfoOf(ctx context.Context, db database.Lister, t mediafiles.Title) (*Info, error) {
	ss, err := Seasons(ctx, db, t.ID, time.Now())
	if err != nil {
		return nil, err
	}
	si := &Info{DetailsSource: t.MetadataSource, EpisodeOrder: strOrEmpty(t.EpisodeOrder), SeasonChoice: strOrEmpty(t.SeasonChoice), NewSeasons: t.NewPartsPolicy, PackWindow: t.PackWindow,
		Status: t.Status, Network: strOrEmpty(t.Network), AirTime: strOrEmpty(t.AirTime), TimeZone: strOrEmpty(t.TimeZone), Seasons: ss}
	if g := strOrEmpty(t.EpisodeGroupID); g != "" {
		si.EpisodeGroup = &EpisodeGroupRef{ID: g}
	}
	for _, s := range ss {
		if s.Number > 0 {
			si.SeasonCount++
		}
		// Specials count toward "X of Y episodes" only when kept up to date.
		if s.Number > 0 || s.KeepUpToDate {
			si.Episodes += s.Episodes
			si.NotOutYet += s.NotOutYet
			si.InLibrary += s.InLibrary
		}
		si.Missing += s.Missing
		si.BetterWanted += s.BetterWanted
		si.Downloading += s.Downloading
		si.Failed += s.Failed
		for _, issue := range s.Issues {
			si.Issues = addStatusIssue(si.Issues, issue.State, issue.Reason)
		}
		if s.NextAirDate != nil && (si.NextAirDate == nil || s.NextAirDate.Before(*si.NextAirDate)) {
			si.NextAirDate = s.NextAirDate
		}
	}
	if si.LastAirDate, err = LastAired(ctx, db, t.ID, time.Now()); err != nil {
		return nil, err
	}
	return si, nil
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
	InLibrary    int           `json:"in_library"`    // episodes with a file in either library folder
	Missing      int           `json:"missing"`       // aired, kept up to date, no file yet
	BetterWanted int           `json:"better_wanted"` // in the Library, a better copy is sought
	NotOutYet    int           `json:"not_out_yet"`
	Kept         int           `json:"kept"`        // episodes whose own Keep up to date switch is on
	Downloading  int           `json:"downloading"` // a Downloader took a copy (downloading, stalled, importing)
	Failed       int           `json:"failed"`      // the download failed or its import needs a decision
	NextAirDate  *time.Time    `json:"next_air_date,omitempty"`
	NextAirDay   string        `json:"next_air_day,omitempty"` // the show's own air day of that episode
	Dropped      bool          `json:"dropped,omitempty"`
}

// Seasons summarises a show's episodes and counts copies in a second library
// folder when there is no primary copy.
func Seasons(ctx context.Context, db database.Lister, titleID int64, now time.Time) ([]SeasonSummary, error) {
	parts, err := database.Select[mediafiles.Part](ctx, db, "parts", "title_id = ? AND kind = 'season' ORDER BY number", titleID)
	if err != nil {
		return nil, err
	}
	out := make([]SeasonSummary, 0, len(parts))
	index := map[int64]int{}
	for i, p := range parts {
		out = append(out, SeasonSummary{Number: library.Deref(p.Number), Name: p.Name, KeepUpToDate: p.KeepUpToDate, Dropped: p.DroppedAt != nil})
		index[p.ID] = i
	}
	if len(parts) == 0 {
		return out, nil
	}
	if grouped, err := library.HasEpisodeGroup(ctx, db, titleID); err != nil || grouped {
		if err != nil {
			return nil, err
		}
		return groupSeasons(ctx, db, titleID, now, parts)
	}
	// One query for every season of the show instead of one per season. The
	// main Version is looked up once (by the show's id), not once per episode.
	rows, err := db.QueryContext(ctx, `SELECT i.part_id, i.air_date, COALESCE(i.air_day, ''), i.keep_up_to_date, CASE WHEN s.file_id IS NULL AND `+mediafiles.ShowOtherFolderFileSQL+` IS NOT NULL THEN 'in_library' ELSE COALESCE(s.state, '') END,
		`+mediafiles.ShowEpisodeHasFileSQL+`, COALESCE(s.last_reason, '') FROM items i
		LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = (SELECT id FROM versions WHERE title_id = ? ORDER BY is_main DESC, id LIMIT 1)
		WHERE i.part_id IN (SELECT id FROM parts WHERE title_id = ? AND kind = 'season')`, titleID, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var part int64
		var air sql.NullString
		var day string
		var keep bool
		var state, reason string
		var hasFile bool
		if err := rows.Scan(&part, &air, &day, &keep, &state, &hasFile, &reason); err != nil {
			return nil, err
		}
		idx, ok := index[part]
		if !ok {
			continue
		}
		out[idx].tally(air, day, keep, state, hasFile, now)
		out[idx].Issues = addStatusIssue(out[idx].Issues, state, reason)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// tally counts one episode of a season: its air date, its Keep up to date
// switch, the main Version's Slot state and whether the Slot holds a File.
// An episode with a File is in the Library whatever its state or air time
// says (a search or a better copy on the way, an air time later today).
func (ss *SeasonSummary) tally(air sql.NullString, day string, keep bool, state string, hasFile bool, now time.Time) {
	ss.Episodes++
	if keep {
		ss.Kept++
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
	if hasFile && st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
		ss.InLibrary++
		switch st {
		case mediafiles.SlotNotOutYet, mediafiles.SlotWanted, mediafiles.SlotChosen:
			return
		}
	}
	switch st {
	case mediafiles.SlotInLibrary:
		ss.InLibrary++
	case mediafiles.SlotBetterWanted:
		ss.InLibrary++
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
