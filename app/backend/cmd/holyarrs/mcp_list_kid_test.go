package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/accounts"
)

// The list tools read the real Library routes, so a Kid's AI key lists only
// what the Kid may see, with or without the titles not in the Library yet.
func TestMCPListToolsKeepKidLimits(t *testing.T) {
	k := newKidRig(t)
	k.owner.call("PUT", "/api/v1/settings/ai", `{"enabled":true}`, 200)
	if err := k.st.WriteCore(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE users SET perms = '["ask","settings"]' WHERE id = ?`, k.kai.id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var made struct {
		Key string `json:"key"`
	}
	_ = json.Unmarshal(k.kai.call("POST", "/api/v1/auth/keys", `{"label":"claude","scopes":["mcp"]}`, 201), &made)
	if made.Key == "" {
		t.Fatal("no key")
	}
	rpc := func(name, args string) string {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
		req, _ := http.NewRequest("POST", k.srv.URL+"/api/v1/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(accounts.APIKeyHeader, made.Key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || strings.Contains(string(b), `"isError":true`) {
			t.Fatalf("%s: %d %s", name, resp.StatusCode, b)
		}
		return string(b)
	}
	for _, args := range []string{`{"kind":"movie"}`, `{"kind":"movie","missing":true}`} {
		b := rpc("list_library", args)
		if n := mentionsBlocked(b); n != "" {
			t.Fatalf("list_library %s showed %s: %s", args, n, b)
		}
		if strings.Contains(args, "missing") && !strings.Contains(b, "Paper Kite") {
			t.Fatalf("allowed title missing from %s: %s", args, b)
		}
	}
}
