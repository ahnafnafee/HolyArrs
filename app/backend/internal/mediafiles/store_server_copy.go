package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// ServerCopy is the copy of a movie or an episode a media server holds.
// Season and Episode are 0 for a movie.
type ServerCopy struct {
	Season, Episode int
	// Name is the file's name on the server, without folder or extension.
	Name string
	// MediaInfo has the keys the file inspection writes (resolution,
	// video_codec, audio_codec, hdr).
	MediaInfo map[string]any
}

// ServerCopyRow is one id (tmdb:1, tvdb:2, imdb:tt3) of a ServerCopy.
type ServerCopyRow struct {
	Kind, Ref string
	Copy      ServerCopy
}

// ReplaceServerCopies keeps one server's whole read of copy qualities.
func ReplaceServerCopies(tx *sql.Tx, serverID int64, rows []ServerCopyRow) error {
	if _, err := tx.Exec("DELETE FROM server_copies WHERE media_server_id = ?", serverID); err != nil {
		return err
	}
	// Two libraries can hold the same title: the better picture counts.
	type key struct {
		kind, ref       string
		season, episode int
	}
	best := map[key]ServerCopy{}
	for _, r := range rows {
		k := key{r.Kind, r.Ref, r.Copy.Season, r.Copy.Episode}
		if old, ok := best[k]; !ok || r.Copy.Resolution() > old.Resolution() {
			best[k] = r.Copy
		}
	}
	st, err := tx.Prepare(`INSERT OR REPLACE INTO server_copies(media_server_id, kind, ref, season, episode, name, media_info)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer st.Close()
	for k, c := range best {
		info, err := json.Marshal(c.MediaInfo)
		if err != nil {
			return err
		}
		if _, err := st.Exec(serverID, k.kind, k.ref, k.season, k.episode, c.Name, string(info)); err != nil {
			return err
		}
	}
	return nil
}

// HasServerCopies says any copy quality of the server is kept.
func HasServerCopies(ctx context.Context, q database.Querier, serverID int64) bool {
	var one int
	return q.QueryRowContext(ctx, "SELECT 1 FROM server_copies WHERE media_server_id = ? LIMIT 1", serverID).Scan(&one) == nil
}

// ServerCopies are the copies the media servers hold of the
// movie or show with any of ids, the best one per season and episode.
func ServerCopies(ctx context.Context, q database.Lister, kind string, ids map[string]string) (map[[2]int]ServerCopy, error) {
	return serverCopies(ctx, q, kind, ids, -1, -1)
}

// ServerCopyOf is ServerCopies for one movie (0, 0) or episode.
func ServerCopyOf(ctx context.Context, q database.Lister, kind string, ids map[string]string, season, episode int) (ServerCopy, bool, error) {
	out, err := serverCopies(ctx, q, kind, ids, season, episode)
	c, ok := out[[2]int{season, episode}]
	return c, ok, err
}

// serverCopies reads every episode's copy when season is -1.
func serverCopies(ctx context.Context, q database.Lister, kind string, ids map[string]string, season, episode int) (map[[2]int]ServerCopy, error) {
	refs := []string{}
	for _, k := range []string{"tmdb", "tvdb", "imdb"} {
		if v := strings.TrimSpace(ids[k]); v != "" {
			refs = append(refs, k+":"+v)
		}
	}
	if len(refs) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(refs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT season, episode, name, media_info FROM server_copies
		WHERE kind = ? AND ref IN (SELECT value FROM json_each(?)) AND (? < 0 OR season = ? AND episode = ?)
		ORDER BY media_server_id`, kind, string(b), season, season, episode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[2]int]ServerCopy{}
	for rows.Next() {
		var c ServerCopy
		var info string
		if err := rows.Scan(&c.Season, &c.Episode, &c.Name, &info); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(info), &c.MediaInfo)
		k := [2]int{c.Season, c.Episode}
		if old, ok := out[k]; !ok || c.Resolution() > old.Resolution() {
			out[k] = c
		}
	}
	return out, rows.Err()
}

// Resolution is the copy's lines (1080), 0 when the server did not say.
func (c ServerCopy) Resolution() int {
	return releasename.Parse(c.judgeName(), releasename.Hints{}).Resolution.Value
}

// judgeName is the name the copy's quality is judged by. A name that says
// nothing about the source gets the best one short of a remux, so only a
// clearly better Release replaces it.
func (c ServerCopy) judgeName() string {
	name := JudgeName(c.Name, c.MediaInfo)
	if releasename.Parse(name, releasename.Hints{}).Source.Value == "" {
		return name + " BluRay"
	}
	return name
}

// Words are the copy's quality for people: "1080p · HEVC · EAC3".
func (c ServerCopy) Words() string {
	var out []string
	if r, _ := c.MediaInfo["resolution"].(string); r != "" {
		out = append(out, r)
	}
	if h, _ := c.MediaInfo["hdr"].(string); h != "" {
		out = append(out, h)
	}
	if v, _ := c.MediaInfo["video_codec"].(string); v != "" {
		out = append(out, strings.ToUpper(v))
	}
	if a, _ := c.MediaInfo["audio_codec"].(string); a != "" {
		out = append(out, AudioLabel(a))
	}
	return strings.Join(out, " · ")
}

// GoodEnough says the copy already reaches the Pick rules' good enough.
func (c ServerCopy) GoodEnough(t Title, rules PickRulesBody) bool {
	// A picture sharper than any step the rules take is not to be replaced.
	top := 0
	for _, s := range rules.Steps {
		top = max(top, stepResolution(s.Quality))
	}
	if top > 0 && c.Resolution() > top {
		return true
	}
	return ReachesGoodEnoughFor(c.judgeName(), t, rules)
}

// Current is the copy as the one to beat, nil when its quality cannot be
// placed on a quality step.
func (c ServerCopy) Current(t Title, rules PickRulesBody) *Current {
	cur := CurrentOfTitleFile(c.judgeName(), 0, time.Time{}, nil, t, rules)
	if cur.Step == "" {
		return nil
	}
	cur.Release = c.Name
	// A quality the rules do not list stands as the best listed step at or
	// below it, so a 4K copy is not beaten by any 1080p release. One below
	// every listed step stays as it is: any allowed release beats it.
	if stepIndex(rules, cur.Step) < 0 {
		best := -1
		for i, s := range rules.Steps {
			if !ladderBelow(cur.Step, s.Quality) && slices.Index(Ladder, s.Quality) >= 0 && (best < 0 || rankStep(rules, i) > rankStep(rules, best)) {
				best = i
			}
		}
		if best >= 0 {
			cur.Step = rules.Steps[best].Quality
		}
	}
	return &cur
}

// SetUpgradeOverServer marks a title added to get better copies than the
// media server holds.
func SetUpgradeOverServer(tx *sql.Tx, titleID int64) error {
	_, err := tx.Exec("INSERT OR IGNORE INTO server_upgrades(title_id) VALUES (?)", titleID)
	return err
}

// UpgradesOverServer says the title was marked by SetUpgradeOverServer.
func UpgradesOverServer(ctx context.Context, q database.Querier, titleID int64) bool {
	var one int
	err := q.QueryRowContext(ctx, "SELECT 1 FROM server_upgrades WHERE title_id = ?", titleID).Scan(&one)
	return err == nil
}

// DefaultRules are the Pick rules a new movie or show gets when none are
// chosen: its first Library folder's, else the everyday rules.
func DefaultRules(ctx context.Context, q database.Querier, kind string) (PickRulesBody, error) {
	var body string
	err := q.QueryRowContext(ctx, `SELECT body FROM pick_rules WHERE id = COALESCE(
		(SELECT default_pick_rules_id FROM library_folders WHERE kind = ? ORDER BY id LIMIT 1),
		(SELECT id FROM pick_rules WHERE name = ?))`, kind, GoodEverydayName).Scan(&body)
	var out PickRulesBody
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal([]byte(body), &out)
}
