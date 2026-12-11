package downloads

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// callerRig serves the Downloads routes with the caller named by the
// X-Test-Caller header: owner, member (settings permission), plugin
// (owner-like scopes), or none.
func callerRig(t *testing.T) (*httptest.Server, *database.Store) {
	t.Helper()
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := &Handlers{Deps: Deps{Store: s, Library: &library.Service{Store: s, Metadata: metadata.Lab()}}}
	m := http.NewServeMux()
	h.Routes(m)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callers := map[string]webserver.Caller{
			"owner":           {UserID: 1, Via: "session", Role: webserver.RoleOwner},
			"owner-key-write": {UserID: 1, Via: "api_key", Role: webserver.RoleOwner, Scopes: []string{webserver.ScopeWrite}},
			"owner-key-admin": {UserID: 1, Via: "api_key", Role: webserver.RoleOwner, Scopes: []string{webserver.ScopeAdmin}},
			"owner-local":     {UserID: 1, Via: "local_network", Role: webserver.RoleOwner},
			"member":          {UserID: 2, Via: "session", Role: webserver.RoleMember, Perms: []webserver.Perm{webserver.PermSettings}},
			// A plugin holding downloads.rules.change, even as an owner's token.
			"plugin": {Via: "plugin", PluginID: "p", Scopes: []string{"downloads.rules.change"}},
			"plugin-owner": {UserID: 1, Via: "plugin", PluginID: "p", Role: webserver.RoleOwner,
				Scopes: []string{"downloads.rules.change"}},
		}
		if c, ok := callers[r.Header.Get("X-Test-Caller")]; ok {
			r = r.WithContext(webserver.ContextWith(r.Context(), c))
		}
		m.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, s
}

func send(t *testing.T, caller, method, url, body string, want int) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Caller", caller)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Fatalf("%s %s as %s: %d, want %d: %s", method, url, caller, resp.StatusCode, want, b)
	}
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	return out
}

// rulesBody is a saved rule's body from GET, with release_policy set only
// when policy is not nil.
func rulesPUT(t *testing.T, srv *httptest.Server, id string, policy *string) string {
	t.Helper()
	got := send(t, "owner", "GET", srv.URL+"/api/v1/pick-rules/"+id, "", 200)
	b := got["body"].(map[string]any)
	delete(b, "release_policy")
	if policy != nil {
		b["release_policy"] = *policy
	}
	return body(map[string]any{"name": got["name"], "kinds": got["kinds"], "body": b})
}

func storedPolicy(t *testing.T, s *database.Store, id int64) string {
	t.Helper()
	var p struct {
		Body struct {
			ReleasePolicy string `json:"release_policy"`
		} `json:"body"`
	}
	var raw string
	if err := s.Read().QueryRowContext(context.Background(), `SELECT body FROM pick_rules WHERE id = ?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &p.Body); err != nil {
		t.Fatal(err)
	}
	return p.Body.ReleasePolicy
}

func countPolicyRows(t *testing.T, s *database.Store, policy string) int {
	t.Helper()
	var n int
	if err := s.Read().QueryRow(`SELECT count(*) FROM pick_rules WHERE body LIKE ?`, `%"release_policy":"`+policy+`"%`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPickRulesReleasePolicyAuthorization(t *testing.T) {
	srv, s := callerRig(t)
	list := send(t, "owner", "GET", srv.URL+"/api/v1/pick-rules", "", 200)["pick_rules"].([]any)
	first := list[0].(map[string]any)
	id := int64(first["id"].(float64))
	url := srv.URL + "/api/v1/pick-rules/" + strconv.FormatInt(id, 10)
	str := func(v string) *string { return &v }

	// A member and a plugin cannot choose a provider on create or edit.
	for _, who := range []string{"member", "plugin", "plugin-owner", "owner-key-write", "owner-local", "none"} {
		send(t, who, "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("review-policy")), 403)
		if got := storedPolicy(t, s, id); got != "" {
			t.Fatalf("%s set policy %q", who, got)
		}
		in := rulesPUT(t, srv, strconv.FormatInt(id, 10), str("review-policy"))
		in = strings.Replace(in, `"name":"`+first["name"].(string)+`"`, `"name":"new `+who+`"`, 1)
		send(t, who, "POST", srv.URL+"/api/v1/pick-rules", in, 403)
	}

	// The owner may.
	send(t, "owner", "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("review-policy")), 200)
	if got := storedPolicy(t, s, id); got != "review-policy" {
		t.Fatalf("owner policy = %q", got)
	}

	// Other writers of stock profiles (arr API, import, TRaSH) go through the
	// library and neither clear nor set the provider.
	var cur mediafiles.PickRules
	if err := database.Get(context.Background(), s.Read(), "pick_rules", id, &cur); err != nil {
		t.Fatal(err)
	}
	cur.Body.ReleasePolicy = ""
	if _, err := library.UpdatePickRules(context.Background(), s, id, library.PickRulesInput{Name: cur.Name, Kinds: cur.Kinds, Body: cur.Body}, database.System); err != nil {
		t.Fatal(err)
	}
	if got := storedPolicy(t, s, id); got != "review-policy" {
		t.Fatalf("library update left %q, want review-policy", got)
	}
	cur.Body.ReleasePolicy = "sneaky"
	if _, err := library.CreatePickRules(context.Background(), s, library.PickRulesInput{Name: "fresh", Kinds: cur.Kinds, Body: cur.Body}, database.System); err != nil {
		t.Fatal(err)
	}
	if n := countPolicyRows(t, s, "sneaky"); n != 0 {
		t.Fatalf("library create kept an unapproved provider")
	}

	send(t, "owner-key-admin", "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("review-policy")), 200)

	// Omitted keeps it, for anyone; so does sending the same value back.
	for _, who := range []string{"member", "plugin", "owner"} {
		send(t, who, "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), nil), 200)
		if got := storedPolicy(t, s, id); got != "review-policy" {
			t.Fatalf("%s omit left %q, want review-policy", who, got)
		}
	}
	send(t, "member", "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("review-policy")), 200)

	// Nobody but the owner changes or clears it.
	for _, who := range []string{"member", "plugin", "plugin-owner", "owner-key-write", "owner-local"} {
		send(t, who, "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("")), 403)
		send(t, who, "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("other")), 403)
		if got := storedPolicy(t, s, id); got != "review-policy" {
			t.Fatalf("%s changed policy to %q", who, got)
		}
	}

	// An explicit empty value from the owner clears it.
	send(t, "owner", "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), str("")), 200)
	if got := storedPolicy(t, s, id); got != "" {
		t.Fatalf("owner clear left %q", got)
	}

	// Without a provider, a member's ordinary edit still works.
	send(t, "member", "PUT", url, rulesPUT(t, srv, strconv.FormatInt(id, 10), nil), 200)
}
