package subtitles

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/subtext"
)

// Handlers serves the subtitle HTTP routes.
type Handlers struct {
	store   *database.Store
	secrets *secrets.Vault
	svc     *Service
	// Metadata, when set, gives the missing list its titles' names in the page's language.
	Metadata metadata.Provider
}

// NewHandlers builds the subtitle routes on top of a store, the key vault and
// the subtitle service.
func NewHandlers(store *database.Store, vault *secrets.Vault, svc *Service) *Handlers {
	return &Handlers{store: store, secrets: vault, svc: svc}
}

// Routes registers the subtitle routes on m.
func (a *Handlers) Routes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/subtitles/languages", a.subtitleLanguages)
	m.HandleFunc("GET /api/v1/settings/subtitles", a.getSubtitleSettings)
	m.HandleFunc("PUT /api/v1/settings/subtitles", a.putSubtitleSettings)
	m.HandleFunc("GET /api/v1/titles/{id}/subtitles", a.titleSubtitles)
	m.HandleFunc("PUT /api/v1/titles/{id}/subtitle-wish", a.putSubtitleWish)
	m.HandleFunc("GET /api/v1/settings/subtitles/translator", a.getTranslator)
	m.HandleFunc("PUT /api/v1/settings/subtitles/translator", a.putTranslator)
	m.HandleFunc("POST /api/v1/settings/subtitles/translator/test", a.testTranslator)
	m.HandleFunc("POST /api/v1/files/{id}/subtitles/translate", a.translateSubtitle)
	m.HandleFunc("POST /api/v1/subtitles/search", a.searchSubtitles)
	m.HandleFunc("GET /api/v1/subtitles/missing", a.missingSubtitles)
	m.HandleFunc("POST /api/v1/subtitles/missing/search", a.searchMissingSubtitles)
	m.HandleFunc("POST /api/v1/files/{id}/subtitles/choices", a.subtitleChoices)
	m.HandleFunc("POST /api/v1/files/{id}/subtitles/choose", a.chooseSubtitle)
	m.HandleFunc("POST /api/v1/subtitles/{id}/sync", a.syncSubtitle)
	m.HandleFunc("POST /api/v1/subtitles/{id}/sync/undo", a.undoSyncSubtitle)
	m.HandleFunc("POST /api/v1/subtitles/{id}/turn-down", a.turnDownSubtitle)
	m.HandleFunc("POST /api/v1/subtitles/{id}/clean", a.cleanSubtitle)
	m.HandleFunc("POST /api/v1/titles/{id}/subtitles/clean", a.cleanTitleSubtitles)
	m.HandleFunc("POST /api/v1/subtitles/clean", a.cleanAllSubtitles)
	m.HandleFunc("GET /api/v1/subtitle-sites", a.listSubtitleSites)
	m.HandleFunc("GET /api/v1/subtitle-sites/kinds", a.subtitleSiteKinds)
	m.HandleFunc("POST /api/v1/subtitle-sites", a.addSubtitleSite)
	m.HandleFunc("PUT /api/v1/subtitle-sites/{id}", a.editSubtitleSite)
	m.HandleFunc("DELETE /api/v1/subtitle-sites/{id}", a.deleteSubtitleSite)
	m.HandleFunc("POST /api/v1/subtitle-sites/{id}/test", a.ServeSiteTest)
}

func subtitleError(w http.ResponseWriter, err error) {
	var fe *sites.Error
	switch {
	case errors.Is(err, ErrNotFound):
		webserver.Fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrMusic), errors.Is(err, ErrNotMain), errors.Is(err, ErrNotBeside),
		errors.Is(err, ErrNotOurs), errors.Is(err, ErrNoUndo), errors.Is(err, subtext.ErrBadFix), errors.Is(err, subtext.ErrNotSubtitle),
		errors.Is(err, ErrNeedsAccount):
		webserver.Fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &fe):
		webserver.Fail(w, http.StatusBadGateway, err.Error())
	default:
		webserver.Fail(w, http.StatusBadRequest, err.Error())
	}
}

func subID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (a *Handlers) subtitleLanguages(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"languages": Languages()})
}

func (a *Handlers) getSubtitleSettings(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, ReadSettings(r.Context(), a.store.Read()))
}

func (a *Handlers) putSubtitleSettings(w http.ResponseWriter, r *http.Request) {
	st := ReadSettings(r.Context(), a.store.Read()) // fields the request leaves out keep their current value
	// A sent clean map replaces the old one whole, so a removed language goes.
	oldClean := st.Clean
	st.Clean = nil
	if !webserver.Decode(w, r, &st, `send any of languages, show_languages, search_movies, search_shows, pass_mark_movie, pass_mark_episode, use_built_in, ignore_picture_tracks, hi_suffix, search_hours, better, better_hours, better_days, batch, adaptive, sync_from_fps, sync_to_fps, sync_step_ms, clean`) {
		return
	}
	if st.Clean == nil {
		st.Clean = oldClean
	}
	if err := SaveSettings(r.Context(), a.store, st, actorOf(r)); err != nil {
		webserver.Fail(w, http.StatusBadRequest, err.Error())
		return
	}
	// Default languages changed, so list what every File now misses.
	_ = a.svc.QueueLook(r.Context())
	webserver.WriteJSON(w, http.StatusOK, ReadSettings(r.Context(), a.store.Read()))
}

// FileView is one main File together with its subtitle state.
type FileView struct {
	FileID       int64      `json:"file_id"`
	ItemID       int64      `json:"item_id"`
	VersionID    int64      `json:"version_id"`
	VersionLabel string     `json:"version_label"`
	RelativePath string     `json:"relative_path"`
	Wish         Resolved   `json:"wish"`
	Subtitles    []Subtitle `json:"subtitles"`
}

const titleSubtitleFilesSQL = `SELECT f.id, f.relative_path, f.version_id, s.item_id, COALESCE(ve.label, '')
FROM files f
JOIN slots s ON s.id = json_extract(f.slot_ids, '$[0]')
LEFT JOIN versions ve ON ve.id = f.version_id
WHERE f.id IN (SELECT value FROM json_each(?))
ORDER BY f.id`

// fileViews reads the Files of one title with their wishes and subtitle rows,
// in the same few queries however many Files there are.
func fileViews(ctx context.Context, db reader, titleID int64, ids []int64) ([]FileView, error) {
	files := []FileView{}
	if len(ids) == 0 {
		return files, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, titleSubtitleFilesSQL, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v FileView
		if err := rows.Scan(&v.FileID, &v.RelativePath, &v.VersionID, &v.ItemID, &v.VersionLabel); err != nil {
			return nil, err
		}
		files = append(files, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	subs, err := ListForMany(ctx, db, ids)
	if err != nil {
		return nil, err
	}
	resolve := newWishResolver(ctx, db)
	for i := range files {
		v := &files[i]
		if v.Wish, err = resolve.For(ctx, titleID, v.VersionID, v.ItemID); err != nil {
			return nil, err
		}
		if v.Subtitles = subs[v.FileID]; v.Subtitles == nil {
			v.Subtitles = []Subtitle{}
		}
	}
	return files, nil
}

func (a *Handlers) titleSubtitles(w http.ResponseWriter, r *http.Request) {
	t, ok := a.titleID(w, r)
	if !ok {
		return
	}
	ctx, db := r.Context(), a.store.Read()
	wishes, err := Wishes(ctx, db, t.ID)
	if err != nil {
		subtitleError(w, err)
		return
	}
	var itemID int64
	if raw := r.URL.Query().Get("item_id"); raw != "" {
		if itemID, err = strconv.ParseInt(raw, 10, 64); err != nil || itemID <= 0 {
			webserver.Fail(w, http.StatusBadRequest, "item_id must be the id of one episode")
			return
		}
	}
	ids, err := FilesOf(ctx, db, t.ID, itemID)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	files, err := fileViews(ctx, db, t.ID, ids)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"wishes": wishes, "files": files})
}

func (a *Handlers) putSubtitleWish(w http.ResponseWriter, r *http.Request) {
	t, ok := a.titleID(w, r)
	if !ok {
		return
	}
	var in struct {
		VersionID int64  `json:"version_id"`
		ItemID    int64  `json:"item_id"`
		Languages []Want `json:"languages"`
		Inherit   bool   `json:"inherit"`
	}
	if !webserver.Decode(w, r, &in, `send {"languages": [{"language": "en", "hearing_impaired": "normal", "forced": false}]}, with version_id or item_id for a Version or an episode, or "inherit": true to remove a wish`) {
		return
	}
	if err := SetWish(r.Context(), a.store, t.ID, in.VersionID, in.ItemID, in.Languages, in.Inherit, actorOf(r)); err != nil {
		subtitleError(w, err)
		return
	}
	// Look at the title's Files right away, from disk only, so its page shows
	// what the new wish is missing without waiting for the schedule.
	if ids, err := FilesOf(r.Context(), a.store.Read(), t.ID, in.ItemID); err == nil {
		for _, id := range ids {
			_, _ = a.svc.Look(r.Context(), id, actorOf(r))
		}
	}
	ws, _ := Wishes(r.Context(), a.store.Read(), t.ID)
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"wishes": ws})
}

func (a *Handlers) queueSubtitleSearch(ctx context.Context, fileID int64) error {
	return a.svc.Queue(ctx, fileID, nil)
}

func (a *Handlers) searchSubtitles(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TitleID int64 `json:"title_id"`
		ItemID  int64 `json:"item_id"`
		FileID  int64 `json:"file_id"`
	}
	if !webserver.Decode(w, r, &in, `send {"title_id": 1}, optionally with "item_id" for one episode, or {"file_id": 1}`) {
		return
	}
	ctx := r.Context()
	var ids []int64
	switch {
	case in.FileID > 0:
		ids = []int64{in.FileID}
	case in.TitleID > 0:
		var kind string
		if a.store.Read().QueryRowContext(ctx, "SELECT kind FROM titles WHERE id = ?", in.TitleID).Scan(&kind) != nil {
			webserver.Fail(w, http.StatusNotFound, "no such Title")
			return
		}
		if kind == "artist" {
			subtitleError(w, ErrMusic)
			return
		}
		var err error
		if ids, err = FilesOf(ctx, a.store.Read(), in.TitleID, in.ItemID); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	default:
		webserver.Fail(w, http.StatusBadRequest, "send a title_id or a file_id")
		return
	}
	for _, id := range ids {
		if err := a.queueSubtitleSearch(ctx, id); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": len(ids), "file_ids": ids, "job_ids": a.subtitleJobIDs(ctx, ids)})
}

// subtitleJobIDs finds the search Job for each File, either the one just
// queued or one already waiting, so a screen can follow it on the Jobs stream.
func (a *Handlers) subtitleJobIDs(ctx context.Context, fileIDs []int64) []int64 {
	out := []int64{}
	for _, id := range fileIDs {
		if jid, ok := a.jobByKey(ctx, KindSearch+":"+strconv.FormatInt(id, 10)); ok {
			out = append(out, jid)
		}
	}
	return out
}

// jobByKey finds the newest Job queued under a dedupe key.
func (a *Handlers) jobByKey(ctx context.Context, key string) (int64, bool) {
	var jid int64
	err := a.store.Read().QueryRowContext(ctx, "SELECT id FROM jobs WHERE dedupe_key = ? ORDER BY id DESC LIMIT 1", key).Scan(&jid)
	return jid, err == nil
}

func (a *Handlers) missingSubtitles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lang := ""
	if v := q.Get("language"); v != "" {
		if lang = NormLanguage(v); lang == "" {
			webserver.Fail(w, http.StatusBadRequest, "unknown language")
			return
		}
	}
	kind := q.Get("kind")
	if kind != "" && kind != "movie" && kind != "episode" {
		webserver.Fail(w, http.StatusBadRequest, "kind must be movie or episode")
		return
	}
	var titleID int64
	if v := q.Get("title"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			webserver.Fail(w, http.StatusBadRequest, "title must be a movie or show id")
			return
		}
		titleID = id
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	ctx, db := r.Context(), a.store.Read()
	if q.Get("ids_only") == "1" {
		ids, err := MissingTitleIDs(ctx, db, MissingFilter{Language: lang, Kind: kind, TitleID: titleID})
		if err != nil {
			webserver.Internal(w, "api", err)
			return
		}
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"title_ids": ids})
		return
	}
	// titles_only=1 answers only the filter's title list; titles=0 leaves it
	// out, so a page can read its rows without naming every title.
	titlesOnly := q.Get("titles_only") == "1"
	var titles []MissingTitle
	if titlesOnly || q.Get("titles") != "0" {
		var err error
		if titles, err = a.missingTitleChoices(r, db); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	if titlesOnly {
		webserver.WriteJSON(w, http.StatusOK, map[string]any{"titles": titles})
		return
	}
	rows, total, err := MissingList(ctx, db, MissingFilter{Language: lang, Kind: kind, TitleID: titleID}, limitOf(r, 100), max(offset, 0))
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	names := map[int64]string{}
	if titles != nil {
		for _, t := range titles {
			names[t.ID] = t.Name
		}
	} else {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.TitleID)
		}
		names = mediafiles.LocalNames(r, a.Metadata, db, ids)
	}
	for i := range rows {
		rows[i].Title = cmp.Or(names[rows[i].TitleID], rows[i].Title)
	}
	out := map[string]any{"missing": rows, "total": total}
	if titles != nil {
		out["titles"] = titles
	}
	webserver.WriteJSON(w, http.StatusOK, out)
}

// missingTitleChoices lists every movie and show with a missing subtitle,
// named in the page's language.
func (a *Handlers) missingTitleChoices(r *http.Request, db database.Lister) ([]MissingTitle, error) {
	titles, err := MissingTitles(r.Context(), db)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(titles))
	for _, t := range titles {
		ids = append(ids, t.ID)
	}
	names := mediafiles.LocalNames(r, a.Metadata, db, ids)
	for i := range titles {
		titles[i].Name = cmp.Or(names[titles[i].ID], titles[i].Name)
	}
	return titles, nil
}

func (a *Handlers) searchMissingSubtitles(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Language string `json:"language"`
		Kind     string `json:"kind"`
		TitleID  int64  `json:"title_id"`
	}
	if !webserver.Decode(w, r, &in, `send {} for every missing subtitle, or {"language": "es", "kind": "movie", "title_id": 1}`) {
		return
	}
	lang := ""
	if in.Language != "" {
		if lang = NormLanguage(in.Language); lang == "" {
			webserver.Fail(w, http.StatusBadRequest, "unknown language")
			return
		}
	}
	if in.Kind != "" && in.Kind != "movie" && in.Kind != "episode" {
		webserver.Fail(w, http.StatusBadRequest, "kind must be movie or episode")
		return
	}
	rows, _, err := MissingList(r.Context(), a.store.Read(), MissingFilter{Language: lang, Kind: in.Kind, TitleID: in.TitleID}, 1000, 0)
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	seen := map[int64]bool{}
	ids := []int64{}
	for _, m := range rows {
		if seen[m.FileID] {
			continue
		}
		seen[m.FileID] = true
		ids = append(ids, m.FileID)
		if err := a.queueSubtitleSearch(r.Context(), m.FileID); err != nil {
			webserver.Internal(w, "api", err)
			return
		}
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": len(ids), "file_ids": ids, "job_ids": a.subtitleJobIDs(r.Context(), ids)})
}

func (a *Handlers) subtitleChoices(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such File")
		return
	}
	res, err := a.svc.Search(r.Context(), id, SearchOptions{Show: true}, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, res)
}

func (a *Handlers) chooseSubtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such File")
		return
	}
	var in struct {
		Site string `json:"site"`
		Key  string `json:"key"`
	}
	if !webserver.Decode(w, r, &in, `send {"site": "Lab subtitle site", "key": "the site's id from the choices"}`) {
		return
	}
	p, err := a.svc.Choose(r.Context(), id, in.Site, in.Key, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	if p == "" {
		// A plugin site makes it in a Job of its own.
		webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"path": "", "making": true})
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"path": p})
}

func (a *Handlers) syncSubtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such subtitle")
		return
	}
	var fix subtext.Fix
	if !webserver.Decode(w, r, &fix, `send any of {"offset_ms": 1500, "breaks": [{"from_ms": 600000, "offset_ms": 4500}], "from_fps": 25, "to_fps": 23.976}`) {
		return
	}
	row, err := a.svc.Sync(r.Context(), id, fix, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, row)
}

// undoSyncSubtitle puts back the text from before a Sync fix.
func (a *Handlers) undoSyncSubtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such subtitle")
		return
	}
	row, err := a.svc.UndoSync(r.Context(), id, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, row)
}

func (a *Handlers) turnDownSubtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such subtitle")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !webserver.Decode(w, r, &in, `send {"reason": "wrong film"}`) {
		return
	}
	if err := a.svc.TurnDown(r.Context(), id, in.Reason, actorOf(r)); err != nil {
		subtitleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Handlers) listSubtitleSites(w http.ResponseWriter, r *http.Request) {
	rs, err := Sites(r.Context(), a.store.Read())
	if err != nil {
		webserver.Internal(w, "api", err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"sites": rs})
}

func (a *Handlers) subtitleSiteKinds(w http.ResponseWriter, r *http.Request) {
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"kinds": offeredKinds()})
}

func (a *Handlers) addSubtitleSite(w http.ResponseWriter, r *http.Request) {
	var in SiteInput
	if !webserver.Decode(w, r, &in, `send {"kind": "podnapisi"} with optional name, url, enabled, limits, allow_local_network and priority, and the account details (username, password, api_key) a site that needs your account asks for`) {
		return
	}
	row, err := AddSite(r.Context(), a.store, a.secrets, in, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusCreated, row)
}

func (a *Handlers) editSubtitleSite(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such Subtitle site")
		return
	}
	var in SiteInput
	if !webserver.Decode(w, r, &in, `send the site's name, url, enabled, limits, allow_local_network and priority; account details only to change them`) {
		return
	}
	row, err := EditSite(r.Context(), a.store, a.secrets, id, in, actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, row)
}

func (a *Handlers) deleteSubtitleSite(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such Subtitle site")
		return
	}
	if err := DeleteSite(r.Context(), a.store, id); err != nil {
		subtitleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ServeSiteTest tests one subtitle site. The reconnect control calls it too.
func (a *Handlers) ServeSiteTest(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such Subtitle site")
		return
	}
	res, err := a.svc.TestSite(r.Context(), id)
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, res)
}

// NewService builds the subtitle service for a server that was not given one.
func NewService(store *database.Store, vault *secrets.Vault, live *webserver.LiveHub, q *jobs.Queue) *Service {
	sv := &Service{Store: store, Vault: vault}
	if live != nil {
		sv.Live = live
	}
	if q != nil {
		sv.Enqueue = func(ctx context.Context, kind string, subj *domain.Subject, params map[string]any, key string) error {
			_, _, err := q.Enqueue(ctx, kind, subj, params, key, domain.System)
			return err
		}
	}
	return sv
}

// titleID reads the {id} Title. It returns false after it has sent a 404.
func (a *Handlers) titleID(w http.ResponseWriter, r *http.Request) (mediafiles.Title, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var t mediafiles.Title
	if err == nil {
		err = database.Get(r.Context(), a.store.Read(), "titles", id, &t)
	}
	if err != nil {
		webserver.Fail(w, http.StatusNotFound, "no such Title")
		return t, false
	}
	return t, true
}

// actorOf returns the signed-in caller, or the owner when the routes run
// without sign-in, as in tests and first-run setup.
func actorOf(r *http.Request) domain.Actor {
	if _, ok := webserver.From(r.Context()); ok {
		return webserver.Actor(r.Context())
	}
	return domain.Actor{Kind: "user", ID: 1}
}

// limitOf returns the ?limit= value, or def when it is missing or out of range.
func limitOf(r *http.Request, def int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 || n > 500 {
		return def
	}
	return n
}

// foundToo reads ?found=true: also clean subtitles other apps left beside the
// videos. Left out, only the ones HolyArrs saved are cleaned.
func foundToo(r *http.Request) bool { return r.URL.Query().Get("found") == "true" }

func (a *Handlers) cleanSubtitle(w http.ResponseWriter, r *http.Request) {
	id, ok := subID(r)
	if !ok {
		webserver.Fail(w, http.StatusNotFound, "no such subtitle")
		return
	}
	changed, err := a.svc.CleanOne(r.Context(), id, foundToo(r), actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"changed": changed})
}

func (a *Handlers) cleanTitleSubtitles(w http.ResponseWriter, r *http.Request) {
	t, ok := a.titleID(w, r)
	if !ok {
		return
	}
	n, err := a.svc.CleanTitle(r.Context(), t.ID, foundToo(r), actorOf(r))
	if err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusOK, map[string]any{"changed": n})
}

func (a *Handlers) cleanAllSubtitles(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.QueueCleanAll(r.Context(), foundToo(r)); err != nil {
		subtitleError(w, err)
		return
	}
	webserver.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": true})
}
