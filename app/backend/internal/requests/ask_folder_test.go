package requests

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// A Library folder chosen when asking is kept on the request and
// used when it is approved: over the person's own folder, not over the
// approver's pick, and never once it is gone.
func TestAskFolderChosenWhenAsking(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	anime, movies := personFolder(t, r, "show", "Anime"), personFolder(t, r, "movie", "Ana movies")
	kids, other := personFolder(t, r, "movie", "Kids movies"), personFolder(t, r, "movie", "Other movies")
	if err := SetPersonFolders(ctx, r.st, r.ana.UserID, PersonFolders{Movie: movies}); err != nil {
		t.Fatal(err)
	}
	folderOf := func(a domain.Ask) int64 {
		t.Helper()
		return copies(t, r, *a.TitleID)[0].folder
	}
	approve := func(res Result, err error, opt ApproveOptions) domain.Ask {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		a, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, opt)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	// Chosen beats the person's own folder.
	res, err := r.svc.Ask(WithAskFolder(ctx, kids), r.ana, "900002")
	if err == nil && (res.Ask.LibraryFolderID == nil || *res.Ask.LibraryFolderID != kids) {
		t.Fatalf("folder not kept on the request: %v", res.Ask.LibraryFolderID)
	}
	if f := folderOf(approve(res, err, ApproveOptions{})); f != kids {
		t.Fatalf("movie in folder %d, want chosen %d", f, kids)
	}
	// The approver's own pick wins over it.
	res, err = r.svc.Ask(WithAskFolder(ctx, kids), r.ana, "900003")
	if f := folderOf(approve(res, err, ApproveOptions{LibraryFolderID: other})); f != other {
		t.Fatalf("approver's pick lost: %d, want %d", f, other)
	}
	// A show lands in the chosen show folder.
	res, err = r.svc.AskShow(WithAskFolder(ctx, anime), r.ana, "tmdb:100", nil)
	if f := folderOf(approve(res, err, ApproveOptions{})); f != anime {
		t.Fatalf("show in folder %d, want %d", f, anime)
	}
	// Someone joining fills a request with no folder; a folder chosen first stays.
	res, err = r.svc.Ask(ctx, r.bo, "693134")
	if err != nil {
		t.Fatal(err)
	}
	if j, err := r.svc.Ask(WithAskFolder(ctx, kids), r.ana, "693134"); err != nil || !j.Joined || j.Ask.LibraryFolderID == nil || *j.Ask.LibraryFolderID != kids {
		t.Fatalf("join did not fill the folder: %+v %v", j, err)
	}
	if _, err := r.svc.Ask(WithAskFolder(ctx, other), r.ana, "693134"); err != nil {
		t.Fatal(err)
	}
	if a, _ := get(ctx, r.st.Read(), res.Ask.ID); a.LibraryFolderID == nil || *a.LibraryFolderID != kids {
		t.Fatalf("first folder replaced: %v", a.LibraryFolderID)
	}
	// A chosen folder removed before approval leaves the usual folder.
	gone := personFolder(t, r, "movie", "Gone")
	res, err = r.svc.Ask(WithAskFolder(ctx, gone), r.bo, "900005")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM library_folders WHERE id = ?", gone); return err }); err != nil {
		t.Fatal(err)
	}
	if a, _ := get(ctx, r.st.Read(), res.Ask.ID); a.LibraryFolderID != nil {
		t.Fatalf("removed folder still on the request: %d", *a.LibraryFolderID)
	}
	if f := folderOf(approve(res, nil, ApproveOptions{})); f == gone {
		t.Fatal("a removed folder was used")
	}
}

// Asks approved straight away use the chosen folder too.
func TestAskFolderAutoApproved(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	kids := personFolder(t, r, "movie", "Kids movies")
	res, err := r.svc.Ask(WithAskFolder(ctx, kids), r.luis, "900002")
	if err != nil || res.Ask.State != domain.AskApproved {
		t.Fatalf("%+v %v", res.Ask, err)
	}
	if f := copies(t, r, *res.Ask.TitleID)[0].folder; f != kids {
		t.Fatalf("auto-approved movie in %d, want %d", f, kids)
	}
}

// Only a folder of the title's kind that titles can be added to may be chosen.
func TestCheckAskFolder(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	movie, show := personFolder(t, r, "movie", "M"), personFolder(t, r, "show", "S")
	look, err := library.AddFolder(ctx, r.st, library.FolderInput{Path: t.TempDir(), Kind: "movie", Label: "Look", LookOnly: true}, nil, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind string
		id   int64
		ok   bool
	}{{"", movie, true}, {"movie", movie, true}, {"show", show, true}, {"movie", show, false}, {"show", movie, false},
		{"artist", movie, false}, {"movie", look.ID, false}, {"movie", 99999, false}, {"movie", -1, false}} {
		if err := CheckAskFolder(ctx, r.st.Read(), c.kind, c.id); (err == nil) != c.ok || (err != nil && !errors.Is(err, ErrAskFolder)) {
			t.Errorf("%s %d: %v", c.kind, c.id, err)
		}
	}
}

// The Requests route takes library_folder_id only from people who manage
// the Library, and only a folder of the right kind.
func TestAskRouteFolder(t *testing.T) {
	r := showRig(t)
	movie, show := personFolder(t, r, "movie", "M"), personFolder(t, r, "show", "S")
	m := http.NewServeMux()
	(&AskHandlers{Svc: r.svc, Store: r.st, Person: func(*http.Request) Person { return r.ana }}).Routes(m)
	member := webserver.Caller{UserID: r.ana.UserID, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk, webserver.PermApprove}}
	staff := webserver.Caller{UserID: r.ana.UserID, Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermAsk, webserver.PermManageLibrary}}
	post := func(who webserver.Caller, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/asks", strings.NewReader(body))
		req = req.WithContext(webserver.ContextWith(req.Context(), who))
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, req)
		return rec
	}
	if rec := post(member, `{"id":"tmdb:900002","library_folder_id":`+strconv.FormatInt(movie, 10)+`}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "manage library") {
		t.Fatalf("member chose a folder: %d %s", rec.Code, rec.Body)
	}
	if rec := post(staff, `{"id":"tmdb:900002","library_folder_id":`+strconv.FormatInt(show, 10)+`}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "library_folder_id") {
		t.Fatalf("show folder for a movie: %d %s", rec.Code, rec.Body)
	}
	if rec := post(staff, `{"id":"tmdb:900002","library_folder_id":`+strconv.FormatInt(movie, 10)+`}`); rec.Code >= 300 || !strings.Contains(rec.Body.String(), `"library_folder_id":`+strconv.FormatInt(movie, 10)) {
		t.Fatalf("staff choice: %d %s", rec.Code, rec.Body)
	}
	// Without a folder nothing changes for anyone.
	if rec := post(member, `{"id":"tmdb:900003"}`); rec.Code >= 300 || strings.Contains(rec.Body.String(), "library_folder_id") {
		t.Fatalf("plain ask: %d %s", rec.Code, rec.Body)
	}
}
