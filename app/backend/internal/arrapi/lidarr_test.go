package arrapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// Prowlarr links music indexers as a Lidarr app. The Lidarr side
// answers its status and indexer calls under /api/v1, and what Prowlarr
// writes there becomes a music Source.
func TestLidarrSide_ProwlarrMakesMusicSource(t *testing.T) {
	st := settingsStore(t)
	v, err := secrets.Open(context.Background(), st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	var saved []domain.Source
	srv := Lidarr(Deps{Store: st, Secrets: v, SourceSaved: func(s domain.Source) { saved = append(saved, s) }})
	ctx := webserver.ContextWith(context.Background(), webserver.Caller{UserID: 1, Via: "api_key", Role: webserver.RoleOwner,
		Perms: webserver.DefaultPerms(webserver.RoleOwner), Scopes: []string{webserver.ScopeCompat}})
	send := func(method, path string, body any) *httptest.ResponseRecorder {
		var b []byte
		if body != nil {
			b, _ = json.Marshal(body)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(b)).WithContext(ctx))
		return rec
	}

	rec := send("GET", "/lidarr/api/v1/system/status", nil)
	var status struct {
		AppName string `json:"appName"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || rec.Code != 200 || status.AppName != "Lidarr" {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Application-Version") != LidarrVersion || status.Version != LidarrVersion {
		t.Fatalf("version header %q body %q", rec.Header().Get("X-Application-Version"), status.Version)
	}

	if rec = send("GET", "/lidarr/api/v1/indexer/schema", nil); rec.Code != 200 {
		t.Fatalf("schema: %d %s", rec.Code, rec.Body)
	}
	h := &handler{side: "lidarr"}
	body := prowlarrBody(h, "torznab", map[string]any{"categories": []any{3000.0, 3010.0}})
	if rec = send("POST", "/lidarr/api/v1/indexer?forceSave=true", body); rec.Code != 201 || len(saved) != 1 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	src := saved[0]
	if !slices.Equal(src.Kinds, []string{"music"}) || !slices.Equal(src.Categories["music"], []int{3000, 3010}) {
		t.Fatalf("source kinds %v categories %v", src.Kinds, src.Categories)
	}
	if rec = send("GET", "/lidarr/api/v1/indexer", nil); rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte(`"Lab Tracker (Prowlarr)"`)) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}

	// Unimplemented routes and the v3 path still return 404.
	for _, p := range []string{"/lidarr/api/v1/movie", "/lidarr/api/v1/qualityprofile"} {
		if rec = send("GET", p, nil); rec.Code != 404 {
			t.Fatalf("%s: %d, want 404", p, rec.Code)
		}
	}
	if rec = send("GET", "/lidarr/api/v3/system/status", nil); rec.Code != 404 {
		t.Fatalf("v3: %d, want 404", rec.Code)
	}
}

func TestLidarrSide_HomepageWidget(t *testing.T) {
	r := newPinRig(t)
	srv := Lidarr(Deps{Store: r.st})
	artist := r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added)
		VALUES (?, '{}', ?, '{}', 'artist', 'A Band', 'a band', 'local', 'import')`, pinStamp, pinStamp)
	r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, state)
		VALUES (?, '{}', ?, '{}', 'artist', 'Removed Band', 'removed band', 'local', 'import', 'removed')`, pinStamp, pinStamp)
	version := r.exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
		VALUES (?, '{}', ?, '{}', ?, 'Main', ?, ?, 'A Band', 1)`, pinStamp, pinStamp, artist, r.rules, r.folder)
	album := r.exec(`INSERT INTO parts (created_at, created_by, updated_at, updated_by, title_id, kind, name, included)
		VALUES (?, '{}', ?, '{}', ?, 'album', 'First Album', 1)`, pinStamp, pinStamp, artist)
	var slots []int64
	for range 2 {
		track := r.exec(`INSERT INTO items (created_at, created_by, updated_at, updated_by, title_id, part_id, kind)
			VALUES (?, '{}', ?, '{}', ?, ?, 'track')`, pinStamp, pinStamp, artist, album)
		slot := r.exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state)
			VALUES (?, '{}', ?, '{}', ?, ?, 'wanted')`, pinStamp, pinStamp, track, version)
		slots = append(slots, slot)
	}
	dl := r.exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
		VALUES (?, '{}', ?, '{}', 'qb', 'qbittorrent', 'torrent', 'http://x')`, pinStamp, pinStamp)
	movie := r.movie("A Movie", "600", 0)
	var movieSlot int64
	if err := r.st.Read().QueryRow("SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?", movie).Scan(&movieSlot); err != nil {
		t.Fatal(err)
	}
	for i, ids := range [][]int64{slots, {movieSlot}} {
		slotIDs, err := json.Marshal(ids)
		if err != nil {
			t.Fatal(err)
		}
		r.exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, slot_ids, external_id, progress, state, started_by)
			VALUES (?, '{}', ?, '{}', ?, ?, ?, 0.5, 'downloading', '{}')`, pinStamp, pinStamp, dl, string(slotIDs), fmt.Sprint(i))
	}
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"artist", []string{`"artistName":"A Band"`}},
		{"wanted/missing", []string{`"totalRecords":1`, `"title":"First Album"`}},
		{"wanted/missing?page=3", []string{`"totalRecords":1`, `"records":[]`}},
		{"queue/status", []string{`"totalCount":1`}},
	} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("GET", "/lidarr/api/v1/"+tc.path, nil))
		if rec.Code != 200 || bytes.Contains(rec.Body.Bytes(), []byte("Removed Band")) {
			t.Errorf("%s: %d %s", tc.path, rec.Code, rec.Body)
		}
		for _, want := range tc.want {
			if !bytes.Contains(rec.Body.Bytes(), []byte(want)) {
				t.Errorf("%s: missing %s in %s", tc.path, want, rec.Body)
			}
		}
	}
}

// The settings key routes take the Lidarr side too, so a key can be made
// for a Lidarr app added in Prowlarr by hand, and removed again.
func TestLidarrSide_KeyRouteAcceptsSide(t *testing.T) {
	if got := sideAllowed("lidarr"); !got {
		t.Fatal("lidarr refused")
	}
	if sideAllowed("readarr") || sideAllowed("") {
		t.Fatal("unknown side allowed")
	}
}
