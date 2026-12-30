package jobs

import "testing"

func TestShownLeavesOutOwnParams(t *testing.T) {
	j := Job{Params: map[string]any{"site_key": "77", "site_link": "/subtitle/77.zip"}}
	got := j.Shown()
	if _, there := got.Params["site_link"]; there || got.Params["site_key"] != "77" {
		t.Errorf("shown %v", got.Params)
	}
	if j.Params["site_link"] != "/subtitle/77.zip" {
		t.Errorf("the Job itself lost a param: %v", j.Params)
	}
	if (Job{}).Shown().Params != nil {
		t.Error("a Job without params got some")
	}
}
