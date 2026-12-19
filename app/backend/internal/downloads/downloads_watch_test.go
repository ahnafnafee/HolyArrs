package downloads

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// viewAs reads the Downloads rows as one person, past the sign-in.
func viewAs(t *testing.T, x *dl41, who webserver.Caller) []DownloadRow {
	t.Helper()
	return viewAt(t, x, who, "/api/v1/downloads/view")
}

// viewAt is viewAs at a given address (?asked=1 for the Requests page).
func viewAt(t *testing.T, x *dl41, who webserver.Caller, url string) []DownloadRow {
	t.Helper()
	a := &Web{Store: x.s, Queue: x.q, Live: webserver.NewLiveHub(webserver.LiveOptions{Heartbeat: time.Second}), Metadata: metadata.Lab()}
	r := httptest.NewRequest("GET", url, nil)
	r = r.WithContext(webserver.ContextWith(r.Context(), who))
	w := httptest.NewRecorder()
	a.DownloadsView(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Downloads []DownloadRow `json:"downloads"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Downloads
}

// Everyone signed in may open Downloads; someone who may not manage the
// Library sees only the downloads for titles they asked for, with no actions.
func TestDownloadsViewOwnAsksOnly(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	exec41(t, x.s, `INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
		(1, 't', '{}', 't', '{}', 'owner', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x'), (3, 't', '{}', 't', '{}', 'bo', 'member', 'x')`)
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at)
		SELECT 1, 't', '{}', 't', '{}', 'movie', '1', 'Salt Choir', 'approved', t.id, 2, 't' FROM titles t LIMIT 1`)
	exec41(t, x.s, `INSERT INTO ask_people (ask_id, user_id, asked_at) VALUES (1, 2, 't')`)

	if got := accounts.RoutePerms["GET /api/v1/downloads/view"]; !(webserver.Caller{Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk}}).Has(got) {
		t.Fatalf("a member cannot open Downloads (%q)", got)
	}
	member := func(id int64) webserver.Caller {
		return webserver.Caller{UserID: id, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk}, Via: "session"}
	}
	mine := viewAs(t, x, member(2))
	if len(mine) != 1 || mine[0].CanAct {
		t.Fatalf("asker rows %+v", mine)
	}
	if other := viewAs(t, x, member(3)); len(other) != 0 {
		t.Fatalf("someone else's download shown: %+v", other)
	}
	// A plugin holding downloads.read reads every download, with no actions.
	if rows := viewAs(t, x, webserver.Caller{Via: "plugin", PluginID: "relay", Scopes: []string{"downloads.read"}}); len(rows) != 1 || rows[0].CanAct {
		t.Fatalf("plugin rows %+v", rows)
	}
	admin := viewAs(t, x, webserver.Caller{UserID: 1, Role: webserver.RoleAdmin, Perms: []webserver.Perm{webserver.PermManageLibrary}, Via: "session"})
	if len(admin) != 1 || !admin[0].CanAct {
		t.Fatalf("admin rows %+v", admin)
	}
	// Someone who approves (but does not run the Library) reads every
	// approved ask's downloads on the Requests page, as plain rows with no actions.
	approver := webserver.Caller{UserID: 3, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk, webserver.PermApprove}, Via: "session"}
	if rows := viewAt(t, x, approver, "/api/v1/downloads/view?asked=1"); len(rows) != 1 || rows[0].CanAct {
		t.Fatalf("approver's Requests rows %+v", rows)
	}
	if rows := viewAs(t, x, approver); len(rows) != 0 {
		t.Fatalf("approver's own Downloads page shows someone else's download: %+v", rows)
	}
	// Every action and the swarm stay with people who manage the Library.
	for _, p := range []string{"POST /api/v1/downloads/{id}/mark-failed", "POST /api/v1/downloads/{id}/remove", "POST /api/v1/downloads/{id}/pause",
		"POST /api/v1/downloads/{id}/resume", "POST /api/v1/downloads/{id}/top", "POST /api/v1/downloads/{id}/recheck", "POST /api/v1/downloads/pause-all",
		"POST /api/v1/downloads/resume-all", "GET /api/v1/downloads/{id}/swarm", "DELETE /api/v1/turned-down/{id}", "POST /api/v1/needs-decision/{id}/decide"} {
		if member(2).Has(accounts.RoutePerms[p]) {
			t.Errorf("a member may use %s", p)
		}
	}
}

// Auto-grabbed downloads from approved asks show the requester, not the
// title creator or approver. When a member asks for a title, an admin
// approves it, and HolyArrs auto-grabs the release, the download's
// "Requested by" must be the member who asked, not the admin who created
// the title or approved the ask.
func TestDownloadsViewAutoGrabRequestedBy(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	// User 1 (owner) creates the title and approves the ask.
	// User 2 (member) requests the title.
	exec41(t, x.s, `INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
		(1, 't', '{}', 't', '{}', 'owner', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x')`)
	// Title created by owner (user 1).
	exec41(t, x.s, `UPDATE titles SET created_by = '{"id":1,"kind":"user"}', updated_by = '{"id":1,"kind":"user"}'`)
	// Member 2 asks for the title; owner 1 approves it.
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at, decided_by, decided_at)
		SELECT 1, 't', '{}', 't', '{}', 'movie', '1', 'Salt Choir', 'approved', t.id, 2, '2020-01-01T00:00:00Z', 1, '2020-01-02T00:00:00Z' FROM titles t LIMIT 1`)
	exec41(t, x.s, `INSERT INTO ask_people (ask_id, user_id, asked_at) VALUES (1, 2, 't')`)
	// Download started by system (auto-grab), not by a user.
	exec41(t, x.s, `UPDATE downloads SET started_by = '{"id":-1,"kind":"system"}'`)

	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Perms: []webserver.Perm{webserver.PermManageLibrary}, Via: "session"}
	rows := viewAs(t, x, owner)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	// The bug: RequestedBy shows "owner" (title creator/approver) instead of "ana" (requester).
	if rows[0].RequestedBy != "ana" {
		t.Fatalf("RequestedBy = %q, want %q", rows[0].RequestedBy, "ana")
	}
}

// An extra-copy request must not take credit for the main download. Two
// different requesters for the same copy are not enough to attribute it.
func TestDownloadsViewAutoGrabRequestedByMultipleAsks(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	exec41(t, x.s, `INSERT INTO users(id, created_at, created_by, updated_at, updated_by, name, role, password_hash) VALUES
		(1, 't', '{}', 't', '{}', 'owner', 'owner', 'x'), (2, 't', '{}', 't', '{}', 'ana', 'member', 'x'), (3, 't', '{}', 't', '{}', 'bo', 'member', 'x')`)
	exec41(t, x.s, `UPDATE titles SET created_by = '{"id":1,"kind":"user"}', updated_by = '{"id":1,"kind":"user"}'`)
	// Ana asks first (asked_at earlier), Bo asks second with different quality.
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at, decided_by, decided_at, quality, quality_name, quality_rules_id, quality_extra)
		SELECT 1, 't', '{}', 't', '{}', 'movie', '1', 'Salt Choir', 'approved', t.id, 2, '2020-01-01T00:00:00Z', 1, '2020-01-02T00:00:00Z', 'standard', 'Standard', 0, 0 FROM titles t LIMIT 1`)
	exec41(t, x.s, `INSERT INTO asks (id, created_at, created_by, updated_at, updated_by, kind, tmdb_id, name, state, title_id, asked_by, asked_at, decided_by, decided_at, quality, quality_name, quality_rules_id, quality_extra, four_k)
		SELECT 2, 't', '{}', 't', '{}', 'movie', '1', 'Salt Choir', 'approved', t.id, 3, '2020-01-03T00:00:00Z', 1, '2020-01-04T00:00:00Z', '4k', '4K', 0, 1, 1 FROM titles t LIMIT 1`)
	exec41(t, x.s, `INSERT INTO ask_people (ask_id, user_id, asked_at) VALUES (1, 2, '2020-01-01T00:00:00Z'), (2, 3, '2020-01-03T00:00:00Z')`)
	exec41(t, x.s, `UPDATE downloads SET started_by = '{"id":-1,"kind":"system"}'`)

	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Perms: []webserver.Perm{webserver.PermManageLibrary}, Via: "session"}
	rows := viewAs(t, x, owner)
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0].RequestedBy != "ana" {
		t.Fatalf("main copy: RequestedBy = %q, want ana", rows[0].RequestedBy)
	}
	exec41(t, x.s, `UPDATE asks SET quality = 'hd', quality_name = 'HD', quality_extra = 0, four_k = 0 WHERE id = 2`)
	if rows := viewAs(t, x, owner); len(rows) != 1 || rows[0].RequestedBy != "owner" {
		t.Fatalf("ambiguous requester should retain title-creator fallback: %+v", rows)
	}
}

// A failed copy whose Slot moved on (searching again, or another copy on
// its way) is no problem any more; one with nothing left still is.
func TestDownloadsViewFailedReplaced(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotSearching, "failed")
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}
	if r := viewAs(t, x, owner); len(r) != 1 || r[0].Phase != "failed" || !r[0].Replaced {
		t.Fatalf("searching again: %+v", r)
	}
	exec41(t, x.s, "UPDATE slots SET state = 'needs_a_decision'")
	if r := viewAs(t, x, owner); len(r) != 1 || r[0].Replaced {
		t.Fatalf("nothing left: %+v", r)
	}
	exec41(t, x.s, "UPDATE slots SET state = 'failed'")
	if r := viewAs(t, x, owner); r[0].Replaced {
		t.Fatalf("just failed: %+v", r)
	}
}

// A failed copy on a needs_a_decision or failed Slot is replaced once another
// download owns the Slot or a newer attempt was made for the same Slot.
func TestDownloadsViewFailedSupersededOnNeedsDecision(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotNeedsADecision, "failed")
	owner := webserver.Caller{UserID: 1, Role: webserver.RoleOwner, Via: "session"}

	var dl1ID, dl1Client, slotID int64
	if err := x.s.Read().QueryRow(`SELECT id, downloader_id FROM downloads LIMIT 1`).Scan(&dl1ID, &dl1Client); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Read().QueryRow(`SELECT id FROM slots LIMIT 1`).Scan(&slotID); err != nil {
		t.Fatal(err)
	}

	// Second downloader so ?client= filtering can hide d2 while slots.active_download_id still points to d2.
	exec41(t, x.s, `INSERT INTO downloaders (id, name, adapter, protocol, url, created_at, created_by, updated_at, updated_by)
		VALUES (99, 'qb2', 'qbittorrent', 'torrent', 'http://127.0.0.1:9999', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	exec41(t, x.s, `INSERT INTO downloads (downloader_id, external_id, slot_ids, state, started_by, created_at, created_by, updated_at, updated_by)
		VALUES (99, 'ext-2', ?, 'finished', '{"id":1,"kind":"user"}', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`, fmt.Sprintf("[%d]", slotID))
	var dl2ID int64
	if err := x.s.Read().QueryRow(`SELECT MAX(id) FROM downloads`).Scan(&dl2ID); err != nil {
		t.Fatal(err)
	}
	exec41(t, x.s, `UPDATE slots SET active_download_id = ? WHERE id = ?`, dl2ID, slotID)

	byID := func(rows []DownloadRow) map[int64]DownloadRow {
		m := make(map[int64]DownloadRow, len(rows))
		for _, r := range rows {
			m[r.ID] = r
		}
		return m
	}

	// Case 1: Active download took over a needs_a_decision Slot (and ?client= filters out d2).
	rows := byID(viewAs(t, x, owner))
	if !rows[dl1ID].Replaced {
		t.Fatalf("case 1: older failed dl1 should be Replaced=true, got %+v", rows[dl1ID])
	}
	if rows[dl2ID].Phase != "needs_a_decision" || rows[dl2ID].Replaced {
		t.Fatalf("case 1: active dl2 should be needs_a_decision and Replaced=false, got %+v", rows[dl2ID])
	}
	filtered := byID(viewAt(t, x, owner, fmt.Sprintf("/api/v1/downloads/view?client=%d", dl1Client)))
	if len(filtered) != 1 || !filtered[dl1ID].Replaced {
		t.Fatalf("case 1 (?client=): dl1 should still be Replaced=true via active_download_id, got %+v", filtered)
	}

	// Case 2: Multiple failed attempts with no active download (needs_a_decision).
	exec41(t, x.s, `UPDATE downloads SET state = 'failed' WHERE id = ?`, dl2ID)
	exec41(t, x.s, `UPDATE slots SET active_download_id = NULL, state = 'needs_a_decision' WHERE id = ?`, slotID)
	rows = byID(viewAs(t, x, owner))
	if !rows[dl1ID].Replaced {
		t.Fatalf("case 2: older failed dl1 should be Replaced=true, got %+v", rows[dl1ID])
	}
	if rows[dl2ID].Replaced {
		t.Fatalf("case 2: newest failed dl2 should be Replaced=false, got %+v", rows[dl2ID])
	}

	// Case 3: Multiple failed attempts on a failed Slot.
	exec41(t, x.s, `UPDATE slots SET state = 'failed' WHERE id = ?`, slotID)
	rows = byID(viewAs(t, x, owner))
	if !rows[dl1ID].Replaced {
		t.Fatalf("case 3: older failed dl1 should be Replaced=true, got %+v", rows[dl1ID])
	}
	if rows[dl2ID].Replaced {
		t.Fatalf("case 3: newest failed dl2 should be Replaced=false, got %+v", rows[dl2ID])
	}

	// Case 4: own_rest consistency past ?limit=1.
	exec41(t, x.s, `UPDATE slots SET state = 'needs_a_decision' WHERE id = ?`, slotID)
	a := &Web{Store: x.s, Queue: x.q, Live: webserver.NewLiveHub(webserver.LiveOptions{Heartbeat: time.Second}), Metadata: metadata.Lab()}
	req := httptest.NewRequest("GET", "/api/v1/downloads/view?limit=1", nil)
	req = req.WithContext(webserver.ContextWith(req.Context(), owner))
	rec := httptest.NewRecorder()
	a.DownloadsView(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Downloads []DownloadRow     `json:"downloads"`
		OwnRest   map[string]RestOf `json:"own_rest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Downloads) != 1 || payload.Downloads[0].ID != dl2ID {
		t.Fatalf("case 4: expected only dl2 on page 1, got %+v", payload.Downloads)
	}
	key := fmt.Sprintf("%d", dl1Client)
	if got := payload.OwnRest[key].Stages["done"]; got != 1 {
		t.Fatalf("case 4: own_rest[%s].stages[done] = %d, want 1 (all: %+v)", key, got, payload.OwnRest)
	}
	if got := payload.OwnRest[key].Stages["failed"]; got != 0 {
		t.Fatalf("case 4: own_rest[%s].stages[failed] = %d, want 0 (all: %+v)", key, got, payload.OwnRest)
	}
}
