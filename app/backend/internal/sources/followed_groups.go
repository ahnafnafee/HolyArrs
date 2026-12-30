package sources

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// Followed release groups (#1623): the feed check notes each new Release
// from a followed group in what it already read. It never changes what the
// feed check grabs and never makes it fail.

const (
	groupReleasesKeep = 30 * 24 * time.Hour
	groupReleasesMax  = 500
)

// ErrNoGroupRelease: no such Release from a followed group.
var ErrNoGroupRelease = errors.New("no such release from a followed group")

// foldGroup is a group name compared loosely: lower case, letters and digits only.
func foldGroup(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type followedGroup struct {
	ID   int64
	Name string
	Auto bool
}

// followedGroups reads the followed groups; an error reads as none.
func followedGroups(ctx context.Context, q database.Lister) []followedGroup {
	rows, err := q.QueryContext(ctx, "SELECT id, name, auto_download FROM followed_groups ORDER BY id")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []followedGroup
	for rows.Next() {
		var g followedGroup
		if rows.Scan(&g.ID, &g.Name, &g.Auto) == nil {
			out = append(out, g)
		}
	}
	return out
}

// groupsFollowed says any group is followed, so the feed reads show categories too.
func groupsFollowed(ctx context.Context, q database.Querier) bool {
	var n int
	_ = q.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM followed_groups)").Scan(&n)
	return n == 1
}

// groupFolds are the followed groups by folded name.
type groupFolds map[string]followedGroup

func followedFolds(ctx context.Context, q database.Lister) groupFolds {
	out := groupFolds{}
	for _, g := range followedGroups(ctx, q) {
		out[foldGroup(g.Name)] = g
	}
	return out
}

// match is the followed group a parsed name comes from.
func (gs groupFolds) match(p releasename.Result) (followedGroup, bool) {
	if len(gs) == 0 || p.Group.Conf == releasename.Unknown {
		return followedGroup{}, false
	}
	f := foldGroup(p.Group.Value)
	if f == "" {
		return followedGroup{}, false
	}
	g, ok := gs[f]
	return g, ok
}

// isNew says a feed name is from a followed group and not noted yet.
func (gs groupFolds) isNew(ctx context.Context, db *sql.DB, sourceID int64, name string, p releasename.Result) bool {
	if _, ok := gs.match(p); !ok {
		return false
	}
	var n int
	_ = db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM group_releases WHERE source_id = ? AND name = ?)", sourceID, name).Scan(&n)
	return n == 0
}

const groupReleasesNotedBatchSQL = `SELECT name FROM group_releases
WHERE source_id = ? AND name IN (SELECT value FROM json_each(?))`

// notedSet returns the subset of names already stored in group_releases for sourceID.
func (gs groupFolds) notedSet(ctx context.Context, db *sql.DB, sourceID int64, names []string) (map[string]bool, error) {
	if len(gs) == 0 || len(names) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(names))
	uniq := make([]string, 0, len(names))
	for _, name := range names {
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			uniq = append(uniq, name)
		}
	}
	raw, err := json.Marshal(uniq)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, groupReleasesNotedBatchSQL, sourceID, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool, len(uniq))
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

// groupKind guesses movie, show or music from a parsed name.
func groupKind(p releasename.Result) string {
	switch {
	case p.Music != nil:
		return "music"
	case p.Show != nil:
		return "show"
	}
	return "movie"
}

// noteGroupReleases stores the feed Releases whose group is followed and
// sends those of groups set to download on their own. Errors are logged.
func (s *Searcher) noteGroupReleases(ctx context.Context, all []found) {
	groups := followedFolds(ctx, s.Store.Read())
	if len(groups) == 0 {
		return
	}
	now := time.Now().UTC()
	var auto []int64
	for _, f := range all {
		p := releasename.Parse(f.item.Title, releasename.Hints{Size: f.item.Size})
		g, ok := groups.match(p)
		if !ok {
			continue
		}
		kind := groupKind(p)
		titleID := s.groupTitle(ctx, kind, p)
		var pub any
		if !f.item.Published.IsZero() {
			pub = database.FormatTime(f.item.Published.UTC())
		}
		var id int64
		err := s.Store.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO group_releases (group_id, source_id, name, link_ref, protocol, size, seeders,
				info_hash, published_at, seen_at, kind, title_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				g.ID, f.src.ID, f.item.Title, cleanLink(f.item.Link, f.keys), f.item.Protocol, f.item.Size, f.item.Seeders,
				strings.ToLower(f.item.InfoHash), pub, database.FormatTime(now), kind, titleID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				id, _ = res.LastInsertId()
			}
			return nil
		})
		if err != nil {
			log.Printf("sources: warning: could not note %q from followed group %s: %v", f.item.Title, g.Name, err)
			continue
		}
		if id > 0 && g.Auto {
			auto = append(auto, id)
		}
	}
	s.pruneGroupReleases(ctx, now)
	for _, id := range auto {
		if err := s.sendGroupAuto(ctx, id, domain.System); err != nil {
			log.Printf("sources: warning: could not send followed group release %d: %v", id, err)
		}
	}
}

// groupTitle is the Library title a parsed name names, or nil.
func (s *Searcher) groupTitle(ctx context.Context, kind string, p releasename.Result) any {
	name := strings.TrimSpace(p.Title.Value)
	if name == "" || kind == "music" {
		return nil
	}
	var id int64
	err := s.Store.Read().QueryRowContext(ctx, `SELECT id FROM titles WHERE kind = ? AND name = ? COLLATE NOCASE
		AND (? = 0 OR year IS NULL OR year = ?) ORDER BY id LIMIT 1`, kind, name, p.Year.Value, p.Year.Value).Scan(&id)
	if err != nil {
		return nil
	}
	return id
}

// pruneGroupReleases keeps 30 days and 500 rows at most.
func (s *Searcher) pruneGroupReleases(ctx context.Context, now time.Time) {
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM group_releases WHERE seen_at < ?", database.FormatTime(now.Add(-groupReleasesKeep))); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM group_releases WHERE id NOT IN (
			SELECT id FROM group_releases ORDER BY seen_at DESC, id DESC LIMIT ?)`, groupReleasesMax)
		return err
	})
	if err != nil {
		log.Printf("sources: warning: could not prune followed group releases: %v", err)
	}
}

// SendGroupRelease sends a stored Release from a followed group to a
// Downloader (0: the first that takes it) as an outside download, marks it
// sent, and returns the Downloader's name. Over its Source's picks limit it is
// not sent, unless a person forces it.
func (s *Searcher) SendGroupRelease(ctx context.Context, id, downloaderID int64, force bool) (string, error) {
	if s.SendOutside == nil {
		return "", errors.New("sending is not available")
	}
	var sourceID int64
	var name, linkRef, protocol, hash string
	err := s.Store.Read().QueryRowContext(ctx, "SELECT source_id, name, link_ref, protocol, info_hash FROM group_releases WHERE id = ?", id).
		Scan(&sourceID, &name, &linkRef, &protocol, &hash)
	if err != nil {
		return "", ErrNoGroupRelease
	}
	var src domain.Source
	if err := database.Get(ctx, s.Store.Read(), "sources", sourceID, &src); err != nil {
		return "", errors.New("the release's Source is gone")
	}
	link, err := GrabLink(ctx, s.Store, s.Secrets, domain.Release{SourceID: sourceID, LinkRef: linkRef})
	if err != nil {
		return "", err
	}
	// The pick counts from before the send, so nothing else can take the last one meanwhile.
	var before sql.NullString
	if err := s.Store.Write(ctx, func(tx *sql.Tx) (err error) {
		now := time.Now().UTC()
		if full := limitReached(ctx, tx, src, now, 0); full != nil && !force {
			return full
		}
		before, err = claimGroupTx(ctx, tx, id, now)
		return err
	}); err != nil {
		return "", err
	}
	dl, err := s.SendOutside(ctx, downloaderID, protocol, name, link, hash, src)
	if err != nil {
		ctx := context.WithoutCancel(ctx)
		return "", errors.Join(err, s.Store.Write(ctx, func(tx *sql.Tx) error { return unclaimGroupTx(ctx, tx, id, before) }))
	}
	return dl, nil
}
