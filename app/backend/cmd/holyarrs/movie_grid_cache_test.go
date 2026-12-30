package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A conditional read with no read connections available can only succeed
// when the handler recognizes the validator before it lists or enriches titles.
func TestMovieGridConditionalReadSkipsBuilding(t *testing.T) {
	_, store, queue := setup(t)
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	h := routes(a, config{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/library/grid?kind=movie", nil)
	first := httptest.NewRecorder()
	h.ServeHTTP(first, req)
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" {
		t.Fatalf("first GET = %d, ETag %q", first.Code, tag)
	}
	db := store.Read()
	max := db.Stats().MaxOpenConnections
	for range max {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	cached := httptest.NewRecorder()
	req = req.Clone(ctx)
	req.Header.Set("If-None-Match", tag)
	h.ServeHTTP(cached, req)
	if cached.Code != 304 || cached.Body.Len() != 0 || ctx.Err() != nil {
		t.Fatalf("conditional GET = %d, context %v", cached.Code, ctx.Err())
	}
}

func TestMovieGridConditionalReadAfterChange(t *testing.T) {
	srv, store, _ := setup(t)
	get := func(tag string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/library/grid?kind=movie", nil)
		if err != nil {
			t.Fatal(err)
		}
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("ETag")
	}
	_, tag := get("")
	if err := seedCombinedScale(t, store, combinedShape{Movies: 3, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	code, changed := get(tag)
	if code != 200 || changed == tag {
		t.Fatalf("after adding movies: %d %s", code, changed)
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name='New name' WHERE kind='movie'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if code, tag := get(changed); code != 200 || tag == changed {
		t.Fatalf("after renaming movies: %d %s", code, tag)
	}
}

// A write between page selection and enrichment must not mix a new title
// name with the old ordering. The next request must observe that write.
func TestMovieGridSelectionAndEnrichmentShareSnapshot(t *testing.T) {
	_, store, queue := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 2, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx, closeRead, err := store.BeginRead(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead()
	keys, err := mediafiles.MovieGridKeys(ctx, store)
	if err != nil || len(keys) != 2 {
		t.Fatalf("selected %d movies: %v", len(keys), err)
	}
	before := keys[0]
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET name='Changed movie' WHERE id=?", before.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	input, err := mediafiles.MoviesByOrderedIDs(ctx, store, []int64{before.ID})
	if err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/library/grid?kind=movie", nil)
	_, rows, err := a.buildTitleRows(req, input, mediafiles.SelectTitleIDs(input), "movie", true)
	if err != nil || len(rows) != 1 || rows[0].Name != before.Name {
		t.Fatalf("enriched rows differ from selected snapshot: projected %q, built %+v: %v", before.Name, rows, err)
	}
	closeRead()
	next, err := mediafiles.MoviesByOrderedIDs(t.Context(), store, []int64{before.ID})
	if err != nil || len(next) != 1 || next[0].Name != "Changed movie" {
		t.Fatalf("fresh rows %+v: %v", next, err)
	}
}

func TestMovieGridSharesOneReadConnection(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 3, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	store.Read().SetMaxOpenConns(1)
	for _, suffix := range []string{"", "&q=movie", "&mode=facets", "&mode=ids", "&group=series"} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/library/grid?kind=movie"+suffix, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-HolyArrs-Language", "es")
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		resp, err := http.DefaultClient.Do(req.WithContext(ctx))
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", suffix, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", suffix, resp.StatusCode)
		}
	}
}

func TestMovieGridInvalidParameterIsJSON(t *testing.T) {
	srv, _, _ := setup(t)
	resp, err := http.Get(srv.URL + "/api/v1/library/grid?kind=movie&sort=unexpected-name")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var reply struct{ Error string }
	if err = json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || reply.Error == "" || strings.Contains(reply.Error, "unexpected-name") {
		t.Fatalf("invalid parameter response: status %d, headers %v, message %q", resp.StatusCode, resp.Header, reply.Error)
	}
}

func TestMovieGridFacetsConditionalAndCachedSkipDB(t *testing.T) {
	_, store, queue := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 4, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var folderID int64
	if err := store.Read().QueryRow("SELECT min(v.library_folder_id) FROM versions v JOIN titles t ON t.id=v.title_id WHERE t.kind='movie'").Scan(&folderID); err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	h := routes(a, config{})

	get := func(ctx context.Context, path, inm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	basePath := "/api/v1/library/grid?kind=movie&mode=facets"
	filteredPath := basePath + "&folder=" + itoa(folderID) + "&show=have"

	firstBase := get(t.Context(), basePath, "")
	if firstBase.Code != http.StatusOK || firstBase.Header().Get("ETag") == "" {
		t.Fatalf("first base facets = %d, ETag %q", firstBase.Code, firstBase.Header().Get("ETag"))
	}
	firstFiltered := get(t.Context(), filteredPath, "")
	var filteredOut struct {
		Matched int `json:"matched_titles"`
	}
	if firstFiltered.Code == http.StatusOK {
		decodeJSON(t, firstFiltered.Body.Bytes(), &filteredOut)
	}
	if firstFiltered.Code != http.StatusOK || firstFiltered.Header().Get("ETag") == "" || filteredOut.Matched == 0 {
		t.Fatalf("first filtered facets = %d, ETag %q, matched %d", firstFiltered.Code, firstFiltered.Header().Get("ETag"), filteredOut.Matched)
	}
	namePage := get(t.Context(), "/api/v1/library/grid?kind=movie&sort=name&limit=2", "")
	if namePage.Code != http.StatusOK {
		t.Fatalf("name page = %d", namePage.Code)
	}

	db := store.Read()
	for range db.Stats().MaxOpenConnections {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}

	for _, tc := range []struct {
		name string
		path string
		etag string
		body []byte
	}{
		{"default", basePath, firstBase.Header().Get("ETag"), firstBase.Body.Bytes()},
		{"filtered", filteredPath, firstFiltered.Header().Get("ETag"), firstFiltered.Body.Bytes()},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		cond := get(ctx, tc.path, tc.etag)
		condErr := ctx.Err()
		cancel()
		if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 || condErr != nil {
			t.Fatalf("%s conditional facets = %d, body %d, context %v", tc.name, cond.Code, cond.Body.Len(), condErr)
		}
		ctx, cancel = context.WithTimeout(t.Context(), 200*time.Millisecond)
		warm := get(ctx, tc.path, "")
		warmErr := ctx.Err()
		cancel()
		if warm.Code != http.StatusOK || !bytes.Equal(warm.Body.Bytes(), tc.body) || warmErr != nil {
			t.Fatalf("%s warm facets = %d, equal=%v, context %v", tc.name, warm.Code, bytes.Equal(warm.Body.Bytes(), tc.body), warmErr)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	sorted := get(ctx, "/api/v1/library/grid?kind=movie&sort=name&mode=facets", "")
	sortedErr := ctx.Err()
	cancel()
	if sorted.Code != http.StatusOK || sortedErr != nil {
		t.Fatalf("sorted cached facets = %d, context %v", sorted.Code, sortedErr)
	}
	var baseOut, sortedOut struct {
		Counts  movieFacetCounts
		Missing int `json:"missing_count"`
		Better  int `json:"better_count"`
	}
	decodeJSON(t, firstBase.Body.Bytes(), &baseOut)
	decodeJSON(t, sorted.Body.Bytes(), &sortedOut)
	if sortedOut.Missing != baseOut.Missing || sortedOut.Better != baseOut.Better || sortedOut.Counts.Status["all"] != baseOut.Counts.Status["all"] {
		t.Fatalf("sorted facets mismatch: got %+v want %+v", sortedOut, baseOut)
	}
}

func TestMovieGridFacetsInvalidateOnEveryInput(t *testing.T) {
	_, store, queue := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 4, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	pc := &parts.Control{Store: store, Reg: jobs.NewRegistry(), Jobs: queue, Drain: time.Second, Logf: func(string, ...any) {}}
	if err := pc.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab(), Parts: pc})
	h := routes(a, config{})

	type facetsReply struct {
		Counts  movieFacetCounts
		Missing int `json:"missing_count"`
		Better  int `json:"better_count"`
	}
	call := func(caller *webserver.Caller, path, inm string) (int, string, facetsReply) {
		t.Helper()
		ctx := t.Context()
		if caller != nil {
			ctx = webserver.ContextWith(ctx, *caller)
		}
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out facetsReply
		if rec.Code == http.StatusOK {
			decodeJSON(t, rec.Body.Bytes(), &out)
		}
		return rec.Code, rec.Header().Get("ETag"), out
	}

	path := "/api/v1/library/grid?kind=movie&mode=facets"
	code, tag0, initial := call(nil, path, "")
	if code != http.StatusOK || tag0 == "" || initial.Counts.Status["all"] != 4 {
		t.Fatalf("initial facets = %d tag=%q %+v", code, tag0, initial)
	}

	if err := store.WriteBookkeeping(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM jobs WHERE id < 0")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := call(nil, path, tag0); code != http.StatusNotModified {
		t.Fatalf("after unrelated bookkeeping write: got %d, want 304", code)
	}

	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE slots SET state='wanted' WHERE item_id IN (SELECT i.id FROM items i JOIN titles t ON t.id=i.title_id WHERE t.name='Fixture Movie 0000')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	code, tag1, afterSlot := call(nil, path, tag0)
	if code != http.StatusOK || tag1 == tag0 || afterSlot.Missing != initial.Missing+1 {
		t.Fatalf("after slot write: code=%d tag=%q missing=%d (was %d)", code, tag1, afterSlot.Missing, initial.Missing)
	}

	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO subtitles(created_at,created_by,updated_at,updated_by,file_id,language,place,origin,state)
			SELECT f.created_at,f.created_by,f.updated_at,f.updated_by,f.id,'en','wish','by_hand','wanted'
			FROM files f JOIN slots sl ON sl.id=json_extract(f.slot_ids,'$[0]') JOIN items i ON i.id=sl.item_id JOIN titles t ON t.id=i.title_id
			WHERE t.name='Fixture Movie 0001' LIMIT 1`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	code, tag2, afterSub := call(nil, path, tag1)
	if code != http.StatusOK || tag2 == tag1 || afterSub.Counts.Subs != initial.Counts.Subs+1 {
		t.Fatalf("after subtitle write: code=%d tag=%q subs=%d (was %d)", code, tag2, afterSub.Counts.Subs, initial.Counts.Subs)
	}

	if err := pc.Set(t.Context(), parts.Subtitles, false, domain.System); err != nil {
		t.Fatal(err)
	}
	code, tag3, afterPartOff := call(nil, path, tag2)
	if code != http.StatusOK || tag3 == tag2 || afterPartOff.Counts.Subs != 0 {
		t.Fatalf("after subtitles part off: code=%d tag=%q subs=%d", code, tag3, afterPartOff.Counts.Subs)
	}
	if err := pc.Set(t.Context(), parts.Subtitles, true, domain.System); err != nil {
		t.Fatal(err)
	}

	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO settings(created_at,created_by,updated_at,updated_by,grp,key,value) VALUES('2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}','links','watch_history','on')`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO watched_local(title_id,season,episode,watched,last_watched_at,updated_at,updated_by) SELECT id,0,0,1,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','{}' FROM titles WHERE name='Fixture Movie 0001'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ownerCaller := &webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}
	memberCaller := &webserver.Caller{UserID: 2, Role: webserver.RoleMember, Via: "session"}
	managerNoUsers := &webserver.Caller{UserID: 3, Role: webserver.RoleMember, Via: "session", Perms: []webserver.Perm{webserver.PermManageLibrary}}
	_, _, ownerOut := call(ownerCaller, path, "")
	_, _, memberOut := call(memberCaller, path, "")
	_, _, managerOut := call(managerNoUsers, path, "")
	if ownerOut.Counts.Watched != 1 || ownerOut.Counts.Subs != 1 || len(ownerOut.Counts.Folders) == 0 {
		t.Fatalf("owner facets unexpected: %+v", ownerOut)
	}
	if memberOut.Counts.Watched != 0 || memberOut.Counts.Subs != 0 || len(memberOut.Counts.Folders) != 0 {
		t.Fatalf("member facets leaked restricted fields: %+v", memberOut)
	}
	if managerOut.Counts.Watched != 0 || managerOut.Counts.Subs != 1 || len(managerOut.Counts.Folders) == 0 {
		t.Fatalf("manager without users perm got wrong facets: %+v", managerOut)
	}
}

func TestMovieGridSearchSkipsExcludedMovieFacts(t *testing.T) {
	_, store, queue := setup(t)
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		var rules int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&rules); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO library_folders (created_at, created_by, updated_at, updated_by, path, kind, label, health, same_disk_as) VALUES ('2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}',?,'movie','Movies','ok','[]')`, t.TempDir())
		if err != nil {
			return err
		}
		folderID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		stmts := []struct {
			q    string
			args []any
		}{
			{`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 400)
				INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, aliases, source_ids, metadata_source, keep_up_to_date, new_parts_policy, release_gate, music_types, why_added, artwork, status, state, refreshed_at)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}','movie', CASE WHEN i=1 THEN 'Alien' ELSE 'Fixture Movie ' || printf('%04d', i) END, CASE WHEN i=1 THEN 'Alien' ELSE 'Fixture Movie ' || printf('%04d', i) END, 2020, '[]', '{}', 'tmdb', 1, 'all', 'released', '[]', 'by_hand', '[]', 'released', 'active', '2026-01-01T00:00:00Z' FROM n`, nil},
			{`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, keep_up_to_date, is_main)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}', id, 'HD', ?, ?, name, 1, 1 FROM titles WHERE kind='movie'`, []any{rules, folderID}},
			{`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, kind, numbers, name, keep_up_to_date, source_ids)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}', id, 'movie', '{}', name, 1, '{}' FROM titles WHERE kind='movie'`, nil},
			{`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}', i.id, v.id, CASE WHEN t.name='Fixture Movie 0002' THEN 'wanted' ELSE 'in_library' END
				FROM titles t JOIN items i ON i.title_id=t.id JOIN versions v ON v.title_id=t.id WHERE t.kind='movie'`, nil},
			{`INSERT INTO files (created_at, created_by, updated_at, updated_by, slot_ids, version_id, relative_path, size, added_at, quality, languages, media_info, release_name, origin, placed_by, role, state)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}', '[' || s.id || ']', v.id, t.name || '.mkv', 1000000, '2026-01-01T00:00:00Z', '{"resolution":1080}', '["en"]', '{"inspection_status":"complete","video_codec":"hevc","container":"mkv","audio_languages":["en","es"],"runtime_seconds":6000}', t.name, 'imported', 'hardlink', 'main', 'present'
				FROM titles t JOIN versions v ON v.title_id=t.id JOIN slots s ON s.version_id=v.id WHERE t.kind='movie' AND s.state='in_library'`, nil},
			{`UPDATE slots SET file_id=(SELECT f.id FROM files f WHERE f.version_id=slots.version_id LIMIT 1) WHERE state='in_library'`, nil},
			{`INSERT INTO subtitles (created_at, created_by, updated_at, updated_by, file_id, language, place, origin, state)
				SELECT '2026-01-01T00:00:00Z','{}','2026-01-01T00:00:00Z','{}', id, 'en', 'wish', 'by_hand', 'wanted' FROM files`, nil},
		}
		for _, st := range stmts {
			if _, err := tx.Exec(st.q, st.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := mediafiles.RebuildTitleSearch(t.Context(), store); err != nil {
		t.Fatal(err)
	}
	a := buildHandlers(services{Store: store, Queue: queue, Metadata: metadata.Lab()})
	h := routes(a, config{})

	get := func(path string) []byte {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
		return rec.Body.Bytes()
	}

	measureAllocs := func(path string) (uint64, []byte) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		body := get(path)
		runtime.ReadMemStats(&after)
		return after.Mallocs - before.Mallocs, body
	}

	get("/api/v1/library/grid?kind=movie&mode=facets")

	allocsFull, _ := measureAllocs("/api/v1/library/grid?kind=movie&mode=facets&kept=on")
	allocsSearch, searchBody := measureAllocs("/api/v1/library/grid?kind=movie&mode=facets&kept=on&q=alien")
	var out struct {
		Counts  movieFacetCounts
		Total   int `json:"kind_total"`
		Matched int `json:"matched_titles"`
		Missing int `json:"missing_count"`
	}
	decodeJSON(t, searchBody, &out)
	if out.Total != 400 || out.Matched != 1 || out.Counts.Status["all"] != 1 || out.Counts.Subs != 1 || out.Counts.Codecs["hevc"] != 1 || out.Missing != 1 {
		t.Fatalf("search facets wrong: %+v", out)
	}
	if allocsSearch*2 >= allocsFull {
		t.Fatalf("narrowed search allocated too much: search=%d full=%d", allocsSearch, allocsFull)
	}
}

func TestMovieGridSearchFacetsKeepGlobalStatusTotals(t *testing.T) {
	srv, store, _ := setup(t)
	if err := seedCombinedScale(t, store, combinedShape{Movies: 5, Shows: 1, EpisodesPerShow: 2, Feeds: 1}, "http://example.invalid", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var primary, secondary int64
	if err := store.Read().QueryRow("SELECT min(id), max(id) FROM library_folders WHERE kind='movie'").Scan(&primary, &secondary); err != nil {
		t.Fatal(err)
	}
	if primary == secondary {
		t.Fatal("expected two movie folders in seed")
	}
	if err := store.Write(t.Context(), func(tx *sql.Tx) error {
		stmts := []struct {
			sql  string
			args []any
		}{
			{`UPDATE titles SET name='Alien', sort_name='Alien' WHERE name='Fixture Movie 0000'`, nil},
			{`UPDATE versions SET library_folder_id=? WHERE title_id=(SELECT id FROM titles WHERE name='Alien')`, []any{primary}},
			{`UPDATE versions SET library_folder_id=? WHERE title_id=(SELECT id FROM titles WHERE name='Fixture Movie 0001')`, []any{primary}},
			{`UPDATE versions SET library_folder_id=? WHERE title_id=(SELECT id FROM titles WHERE name='Fixture Movie 0002')`, []any{secondary}},
			{`UPDATE slots SET state='in_library' WHERE item_id IN (SELECT id FROM items WHERE title_id IN (SELECT id FROM titles WHERE kind='movie'))`, nil},
			{`UPDATE slots SET state='wanted' WHERE item_id IN (SELECT id FROM items WHERE title_id=(SELECT id FROM titles WHERE name='Fixture Movie 0001'))`, nil},
			{`UPDATE slots SET state='better_wanted' WHERE item_id IN (SELECT id FROM items WHERE title_id=(SELECT id FROM titles WHERE name='Fixture Movie 0002'))`, nil},
		}
		for _, st := range stmts {
			if _, err := tx.Exec(st.sql, st.args...); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	type reply struct {
		Counts  movieFacetCounts
		Total   int `json:"kind_total"`
		Matched int `json:"matched_titles"`
		Missing int `json:"missing_count"`
		Better  int `json:"better_count"`
	}
	read := func(suffix string) reply {
		t.Helper()
		var out reply
		decodeJSON(t, do(t, "GET", srv.URL+"/api/v1/library/grid?kind=movie&mode=facets"+suffix, "", http.StatusOK), &out)
		return out
	}
	alien := read("&q=alien")
	if alien.Total != 5 || alien.Matched != 1 || alien.Counts.Status["all"] != 1 || alien.Counts.Status["have"] != 1 || alien.Counts.Status["missing"] != 0 || alien.Missing != 1 || alien.Better != 1 {
		t.Fatalf("q=alien: %+v", alien)
	}
	f1 := read("&q=alien&folder=" + itoa(primary))
	if f1.Counts.Status["all"] != 1 || f1.Missing != 1 || f1.Better != 0 {
		t.Fatalf("q=alien folder1: %+v", f1)
	}
	f2 := read("&q=alien&folder=" + itoa(secondary))
	if f2.Counts.Status["all"] != 0 || f2.Missing != 0 || f2.Better != 1 {
		t.Fatalf("q=alien folder2: %+v", f2)
	}
	none := read("&q=nomatchxyz")
	if none.Total != 5 || none.Matched != 0 || none.Counts.Status["all"] != 0 || none.Missing != 1 || none.Better != 1 {
		t.Fatalf("q=nomatchxyz: %+v", none)
	}
}
