package shows

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// The dry run says how many files the episode name in their name confirms
// and how many it contradicts (placed by the name, or left alone when the
// name is no episode's), not only how many it links; the plan keeps every
// field it had.
func TestPlanShowAdoptCountsAgreements(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	show := filepath.Join(lf.Path, "Lab Show (2025)")
	writeFile(t, filepath.Join(show, "Season 1", "Lab Show - S01E01 - Pilot [WEBDL-1080p].mkv"), strings.Repeat("a", 500))
	writeFile(t, filepath.Join(show, "Season 1", "Lab Show - S01E02 - Return [WEBDL-1080p].mkv"), strings.Repeat("b", 400))
	writeFile(t, filepath.Join(show, "Season 2", "Lab.Show.S02E02.1080p.WEB-DL-GRP.mkv"), strings.Repeat("c", 300))
	writeFile(t, filepath.Join(show, "Specials", "Lab Show - S00E01 - Wrong Name [HDTV-720p].mkv"), strings.Repeat("d", 200))
	p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	c := byFolder(p)["Lab Show (2025)"]
	if c.Status != "matched" || c.Episodes != 3 || c.Unknown != 1 || c.Agree != 1 || c.Disagree != 1 {
		t.Fatalf("status %s, %d episodes, %d unknown, %d agree, %d disagree (%s)", c.Status, c.Episodes, c.Unknown, c.Agree, c.Disagree, c.Why)
	}
	if !strings.Contains(c.Why, "episode names agree in 1 files and disagree in 1") {
		t.Errorf("why %q", c.Why)
	}
	checks := map[string]string{}
	for _, f := range c.Files {
		checks[filepath.Base(f.Path)] = f.Check + " " + strings.Join(f.Episodes, ",")
	}
	want := map[string]string{
		"Lab Show - S01E01 - Pilot [WEBDL-1080p].mkv":    "agree S01E01",
		"Lab Show - S01E02 - Return [WEBDL-1080p].mkv":   "by_name S02E01",
		"Lab.Show.S02E02.1080p.WEB-DL-GRP.mkv":           "number S02E02",
		"Lab Show - S00E01 - Wrong Name [HDTV-720p].mkv": " ",
	}
	for k, v := range want {
		if checks[k] != v {
			t.Errorf("%s: %q, want %q", k, checks[k], v)
		}
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"agree":1`, `"disagree":1`, `"unknown":1`, `"episodes":3`, `"check":"by_name"`, `"files":[`, `"status":"matched"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("plan JSON lacks %s: %s", k, b)
		}
	}
}
