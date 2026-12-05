package hooks

import (
	"context"
	"encoding/json"
	"testing"
)

// TestCheckImportTable: the three answers are read, case and space aside;
// anything else is an error and never a pass.
func TestCheckImportTable(t *testing.T) {
	for _, c := range []struct {
		name, answer, want string
		ok                 bool
	}{
		{"pass", `{"answer":"pass"}`, CheckPass, true},
		{"review with reason", `{"answer":" Review ","reason":"3 tracks short"}`, CheckReview, true},
		{"reject", `{"answer":"REJECT","reason":"virus"}`, CheckReject, true},
		{"unknown word", `{"answer":"maybe"}`, "", false},
		{"empty", `{}`, "", false},
		{"not json", `"pass"`, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newTestBroker(map[string][]string{"chk": {"sources.import-check"}})
			var got ImportCheckJob
			stub(t, b, "chk", ImportCheck, func(j Job) Answer {
				if j.Op != "check" {
					t.Errorf("op %q", j.Op)
				}
				_ = json.Unmarshal(j.Payload, &got)
				return Answer{Data: json.RawMessage(c.answer)}
			})
			a, err := CheckImport(context.Background(), b, "chk", ImportCheckJob{DownloadID: 7, Kind: "album", Title: "X"})
			if (err == nil) != c.ok || a.Answer != c.want {
				t.Fatalf("answer %+v err %v", a, err)
			}
			if got.DownloadID != 7 {
				t.Errorf("plugin got %+v", got)
			}
		})
	}
}

// TestCheckImport_NeedsItsScope: a plugin without the permission is never
// handed a download.
func TestCheckImport_NeedsItsScope(t *testing.T) {
	b := newTestBroker(map[string][]string{"chk": {"sources.releases"}})
	if _, err := CheckImport(context.Background(), b, "chk", ImportCheckJob{}); err != ErrNoProvider {
		t.Fatalf("got %v", err)
	}
}
