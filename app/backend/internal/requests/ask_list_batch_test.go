package requests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// A waiting ask is searching while any job that searches for it waits or
// runs, and only then: not for another title's job, nor for one that ended.
func TestAskStepSeesEverySearchJob(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	res, err := r.svc.Ask(ctx, r.ana, "693134")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{})
	if err != nil || got.TitleID == nil {
		t.Fatalf("approve %+v %v", got, err)
	}
	title := *got.TitleID
	var slot int64
	if err := r.st.Read().QueryRow("SELECT s.id FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = ?", title).Scan(&slot); err != nil {
		t.Fatal(err)
	}
	pinExec(t, r, "UPDATE slots SET state = 'wanted'")
	of := func(kind string, id int64) string { return fmt.Sprintf(`{"type":%q,"id":%d}`, kind, id) }
	for _, c := range []struct {
		name, kind, subject, params, state string
		dedupe                             any
		want                               string
	}{
		{"none", "scan_library", `{}`, "{}", "queued", nil, "waiting"},
		{"scan then search", "scan_title", of("title", title), "{}", "queued", fmt.Sprintf("scan_then_search:%d", title), "searching"},
		{"search wanted", "search_missing", `{}`, "{}", "running", fmt.Sprintf("search_wanted:%d", title), "searching"},
		{"refresh then search", "refresh_title", of("title", title), `{"then":["search_wanted"]}`, "queued", nil, "searching"},
		{"refresh alone", "refresh_title", of("title", title), "{}", "queued", nil, "waiting"},
		{"slot", "search_slot", of("slot", slot), "{}", "running", nil, "searching"},
		{"another slot", "search_slot", of("slot", slot+1000), "{}", "running", nil, "waiting"},
		{"another title", "scan_title", of("title", title+1000), "{}", "queued", fmt.Sprintf("scan_then_search:%d", title+1000), "waiting"},
		{"a season with the slot's number", "search_season", of("part", slot), "{}", "queued", nil, "waiting"},
		{"ended", "search_slot", of("slot", slot), "{}", "done", nil, "waiting"},
	} {
		pinExec(t, r, "DELETE FROM jobs")
		pinExec(t, r, `INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, subject, params, state, dedupe_key, run_after, asked_by)
			VALUES (?, '{}', ?, '{}', ?, ?, ?, ?, ?, ?, '{}')`, pinNow, pinNow, c.kind, c.subject, c.params, c.state, c.dedupe, pinNow)
		vs, err := r.svc.Views(ctx, "1=1")
		if err != nil || len(vs) != 1 {
			t.Fatalf("%s: views %v %v", c.name, vs, err)
		}
		r.svc.AddSteps(ctx, vs, true)
		if vs[0].Step == nil || vs[0].Step.Kind != c.want {
			t.Errorf("%s: step %+v, want %s", c.name, vs[0].Step, c.want)
		}
	}
}

// Who else declined a show is newest first across every id it shares, each
// person once, and a declined ask never names its own decider.
func TestAlsoDeclinedOrderAcrossIDs(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	add := func(state, ids string, by any, day int) {
		pinExec(t, r, `INSERT INTO asks (created_at, created_by, updated_at, updated_by, kind, tmdb_id, ref, source_ids, seasons, name, state, asked_by, asked_at, decided_by, decided_at)
			VALUES (?, '{}', ?, '{}', 'show', '', ?, ?, '[]', 'Show', ?, ?, ?, ?, ?)`, pinNow, pinNow, fmt.Sprint("r", day), ids, state, r.ana.UserID, pinNow, by, fmt.Sprintf("2026-10-%02dT12:00:00.000Z", day))
	}
	add("turned_down", `{"tmdb":"5"}`, r.luis.UserID, 1)
	add("turned_down", `{"imdb":"tt5"}`, r.bo.UserID, 2)
	add("turned_down", `{"imdb":"tt5"}`, r.ana.UserID, 3)
	add("turned_down", `{"tvdb":"9"}`, r.ana.UserID, 4)
	add("asked", `{"tmdb":"5","imdb":"tt5","tvdb":"9"}`, nil, 5)
	vs, err := r.svc.Views(ctx, "1=1")
	if err != nil {
		t.Fatal(err)
	}
	r.svc.AddAlsoDeclined(ctx, vs)
	got := map[string][]string{}
	for _, v := range vs {
		names := []string{}
		for _, w := range *v.AlsoDeclined {
			names = append(names, w.Name)
		}
		got[v.Ref] = names
	}
	for ref, want := range map[string][]string{"r1": {}, "r2": {"ana"}, "r3": {"bo"}, "r4": {}, "r5": {"ana", "bo", "luis"}} {
		if !slices.Equal(got[ref], want) {
			t.Errorf("%s: also declined by %v, want %v", ref, got[ref], want)
		}
	}
}

// Every page of the list carries each ask's step, and a member never reads
// the sign-in name of who decided, on any page.
func TestAskListPagesCarryDetail(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	for _, tmdb := range []string{"693134", "900002", "900003"} {
		res, err := r.svc.Ask(ctx, r.ana, tmdb)
		if err != nil {
			t.Fatal(err)
		}
		r.clock = r.clock.Add(time.Minute)
		if _, err := r.svc.Approve(ctx, res.Ask.ID, r.luis, ApproveOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	m := http.NewServeMux()
	(&AskHandlers{Svc: r.svc, Person: func(*http.Request) Person { return r.ana }}).Routes(m)
	for off := range 3 {
		for _, member := range []bool{false, true} {
			req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/asks?limit=1&offset=%d", off), nil)
			if member {
				req = req.WithContext(webserver.ContextWith(req.Context(), webserver.Caller{Role: "member"}))
			}
			w := httptest.NewRecorder()
			m.ServeHTTP(w, req)
			var out struct {
				Asks   []View
				Total  int
				Counts map[string]int
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Asks) != 1 || out.Total != 3 || out.Counts["processing"] != 3 {
				t.Fatalf("offset %d member %v: %v %s", off, member, err, w.Body)
			}
			v := out.Asks[0]
			if v.Step == nil || v.Step.Kind != "searching" {
				t.Errorf("offset %d member %v: step %+v", off, member, v.Step)
			}
			if member == strings.Contains(w.Body.String(), `"name":"luis"`) || member == (v.AlsoDeclined != nil) {
				t.Errorf("offset %d member %v: %s", off, member, w.Body)
			}
		}
	}
}
