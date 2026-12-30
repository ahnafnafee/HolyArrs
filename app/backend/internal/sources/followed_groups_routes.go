package sources

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Routes for followed release groups (#1623). Owner and admins only.

func (h *Handlers) followedGroupRoutes(m *webserver.Router) {
	m.Handle("GET /api/v1/followed-groups", webserver.PermSettings, http.HandlerFunc(h.listFollowedGroups))
	m.Handle("POST /api/v1/followed-groups", webserver.PermSettings, http.HandlerFunc(h.followGroup))
	m.Handle("PUT /api/v1/followed-groups/{id}", webserver.PermSettings, http.HandlerFunc(h.editFollowedGroup))
	m.Handle("DELETE /api/v1/followed-groups/{id}", webserver.PermSettings, http.HandlerFunc(h.unfollowGroup))
	m.Handle("GET /api/v1/followed-groups/releases", webserver.PermSettings, http.HandlerFunc(h.listGroupReleases))
	m.Handle("POST /api/v1/followed-groups/releases/{id}/download", webserver.PermSettings, http.HandlerFunc(h.downloadGroupRelease))
}

// FollowedGroup is a followed release group with how many releases it has.
type FollowedGroup struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	AutoDownload bool   `json:"auto_download"`
	Releases     int    `json:"releases"`
	CreatedAt    string `json:"created_at"`
}

// GroupRelease is a Release seen from a followed group. Its link is never sent.
type GroupRelease struct {
	ID          int64   `json:"id"`
	GroupID     int64   `json:"group_id"`
	Group       string  `json:"group"`
	SourceID    int64   `json:"source_id"`
	Source      string  `json:"source"`
	Name        string  `json:"name"`
	Protocol    string  `json:"protocol"`
	Size        int64   `json:"size"`
	Seeders     *int    `json:"seeders"`
	PublishedAt *string `json:"published_at"`
	SeenAt      string  `json:"seen_at"`
	SentAt      *string `json:"sent_at"`
	WaitsUntil  *string `json:"waits_until,omitempty"` // when it is tried again: its Source is at its picks limit
	Kind        string  `json:"kind"`
	TitleID     *int64  `json:"title_id"`
	TitleName   *string `json:"title_name"`
	// Parsed is what the name says, for an Add search.
	ParsedTitle string `json:"parsed_title"`
	Year        int    `json:"year,omitempty"`
	Season      int    `json:"season,omitempty"`
	Episode     int    `json:"episode,omitempty"`
}

func (h *Handlers) listFollowedGroups(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Store.Read().QueryContext(r.Context(), `SELECT g.id, g.name, g.auto_download, g.created_at,
		(SELECT count(*) FROM group_releases x WHERE x.group_id = g.id) FROM followed_groups g ORDER BY g.name COLLATE NOCASE`)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []FollowedGroup{}
	for rows.Next() {
		var g FollowedGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.AutoDownload, &g.CreatedAt, &g.Releases); err != nil {
			webserver.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, g)
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) followGroup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name         string `json:"name"`
		AutoDownload bool   `json:"auto_download"`
	}
	if !webserver.Decode(w, r, &in, `body is {"name": "group name", "auto_download": false}`) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if foldGroup(name) == "" || len(name) > 100 {
		webserver.Fail(w, http.StatusBadRequest, "type a release group name")
		return
	}
	var g FollowedGroup
	err := h.Store.Write(r.Context(), func(tx *sql.Tx) error {
		// The same group spelt another way is the same group.
		for _, o := range followedGroups(r.Context(), tx) {
			if foldGroup(o.Name) == foldGroup(name) {
				return errFollowed
			}
		}
		now := database.FormatTime(time.Now().UTC())
		res, err := tx.ExecContext(r.Context(), "INSERT INTO followed_groups (name, auto_download, created_at) VALUES (?, ?, ?)", name, in.AutoDownload, now)
		if err != nil {
			return err
		}
		g.ID, _ = res.LastInsertId()
		g.Name, g.AutoDownload, g.CreatedAt = name, in.AutoDownload, now
		return nil
	})
	if errors.Is(err, errFollowed) {
		webserver.Fail(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, g)
}

var errFollowed = errors.New("this release group is already followed")

func (h *Handlers) editFollowedGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		AutoDownload *bool `json:"auto_download"`
	}
	if !webserver.Decode(w, r, &in, `body is {"auto_download": true}`) {
		return
	}
	if in.AutoDownload == nil {
		webserver.Fail(w, http.StatusBadRequest, `body is {"auto_download": true}`)
		return
	}
	var n int64
	err := h.Store.Write(r.Context(), func(tx *sql.Tx) error {
		res, err := tx.ExecContext(r.Context(), "UPDATE followed_groups SET auto_download = ? WHERE id = ?", *in.AutoDownload, id)
		if err == nil {
			n, _ = res.RowsAffected()
		}
		return err
	})
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n == 0 {
		webserver.Fail(w, http.StatusNotFound, "not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) unfollowGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	err := h.Store.Write(r.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(r.Context(), "DELETE FROM followed_groups WHERE id = ?", id)
		return err
	})
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) listGroupReleases(w http.ResponseWriter, r *http.Request) {
	where, args := "1 = 1", []any{}
	if v := r.URL.Query().Get("group"); v != "" {
		gid, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			webserver.Fail(w, http.StatusBadRequest, "group is a followed group id")
			return
		}
		where, args = "x.group_id = ?", append(args, gid)
	}
	limit, off := queryPage(r, 200)
	args = append(args, limit, off)
	rows, err := h.Store.Read().QueryContext(r.Context(), `SELECT x.id, x.group_id, g.name, x.source_id, coalesce(s.name, ''), x.name, x.protocol,
		x.size, x.seeders, x.published_at, x.seen_at, x.sent_at, x.kind, x.title_id, t.name,
		CASE WHEN x.sent_at IS NULL AND g.auto_download THEN (SELECT min(j.run_after) FROM jobs j WHERE j.kind = 'send_group' AND j.state = 'queued' AND json_extract(j.subject, '$.id') = x.id) END
		FROM group_releases x JOIN followed_groups g ON g.id = x.group_id LEFT JOIN sources s ON s.id = x.source_id
		LEFT JOIN titles t ON t.id = x.title_id WHERE `+where+` ORDER BY x.seen_at DESC, x.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		webserver.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []GroupRelease{}
	for rows.Next() {
		var x GroupRelease
		if err := rows.Scan(&x.ID, &x.GroupID, &x.Group, &x.SourceID, &x.Source, &x.Name, &x.Protocol, &x.Size, &x.Seeders,
			&x.PublishedAt, &x.SeenAt, &x.SentAt, &x.Kind, &x.TitleID, &x.TitleName, &x.WaitsUntil); err != nil {
			webserver.Fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		p := releasename.Parse(x.Name, releasename.Hints{Music: x.Kind == "music"})
		x.ParsedTitle, x.Year = p.Title.Value, p.Year.Value
		if p.Show != nil {
			if len(p.Show.Seasons) > 0 {
				x.Season = p.Show.Seasons[0]
			}
			if len(p.Show.Episodes) > 0 {
				x.Episode = p.Show.Episodes[0]
			}
		}
		out = append(out, x)
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

func (h *Handlers) downloadGroupRelease(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		DownloaderID int64 `json:"downloader_id"`
		Force        bool  `json:"force"`
	}
	if !webserver.DecodeOptional(w, r, &in, `body is {"downloader_id": 0} (0 or left out: the first that takes it)`) {
		return
	}
	dl, err := h.search().SendGroupRelease(r.Context(), id, in.DownloaderID, in.Force)
	if full := sourceFull(err); full != nil {
		SearchError(w, &NeedsForceError{Reasons: []string{full.why}})
		return
	}
	if errors.Is(err, ErrNoGroupRelease) {
		webserver.Fail(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		webserver.Fail(w, http.StatusBadGateway, err.Error())
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"sent": true, "downloader": dl})
}
