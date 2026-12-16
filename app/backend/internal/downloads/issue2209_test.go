package downloads

import (
	"slices"
	"strconv"
	"testing"
)

// The chooser words an edited ready-made set by what the list says it allows (#2209).
func TestPickRulesListSaysWhatEachSetAllows(t *testing.T) {
	srv, _ := callerRig(t)
	find := func() map[string]any {
		for _, r := range send(t, "owner", "GET", srv.URL+"/api/v1/pick-rules", "", 200)["pick_rules"].([]any) {
			if m := r.(map[string]any); m["name"] == "Lossless first" {
				return m
			}
		}
		t.Fatal("no Lossless first")
		return nil
	}
	steps := func(m map[string]any) (out []string) {
		for _, s := range m["allowed"].([]any) {
			out = append(out, s.(string))
		}
		return out
	}
	// No set reads as edited on a fresh install: the seeded rows match the shipped ones.
	for _, r := range send(t, "owner", "GET", srv.URL+"/api/v1/pick-rules", "", 200)["pick_rules"].([]any) {
		if m := r.(map[string]any); m["preset"] != true || m["steps_edited"] != false {
			t.Errorf("%v: preset %v, edited %v", m["name"], m["preset"], m["steps_edited"])
		}
	}
	was := find()
	if got := steps(was); !slices.Equal(got, []string{"lossy_high", "lossless", "lossless_hires"}) || was["stops_at"] != "lossless" || was["steps_edited"] != false {
		t.Fatalf("shipped: %v, %v", got, was["stops_at"])
	}
	url := srv.URL + "/api/v1/pick-rules/" + strconv.FormatInt(int64(was["id"].(float64)), 10)
	got := send(t, "owner", "GET", url, "", 200)
	b := got["body"].(map[string]any)
	for _, s := range b["steps"].([]any) {
		m := s.(map[string]any)
		m["allowed"] = m["quality"] == "lossy_low"
	}
	b["good_enough_at"] = "lossy_low"
	delete(b, "release_policy")
	send(t, "owner", "PUT", url, body(map[string]any{"name": got["name"], "kinds": got["kinds"], "body": b}), 200)
	now := find()
	if got := steps(now); !slices.Equal(got, []string{"lossy_low"}) || now["stops_at"] != "lossy_low" || now["steps_edited"] != true {
		t.Fatalf("edited: %v, %v", got, now["stops_at"])
	}
}
