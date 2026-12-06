package main

import (
	"encoding/json"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediaservers"
)

// Library stats and watch history are for people who manage the Library;
// the watch history switch is the owner's and starts off.
// route: GET /api/v1/library/stats
// route: GET /api/v1/library/stats/watched
// route: POST /api/v1/library/stats/check
// route: GET /api/v1/settings/watch-history
// route: PUT /api/v1/settings/watch-history
func TestLibraryStatsAndWatchHistoryOverHTTP(t *testing.T) {
	t.Parallel()
	r := newAskRig(t)
	var st mediafiles.LibraryStats
	if err := json.Unmarshal(r.owner.call("GET", "/api/v1/library/stats", "", 200), &st); err != nil || len(st.Kinds) == 0 {
		t.Fatalf("stats %+v %v", st, err)
	}
	const fileList = "/api/v1/library/stats?kind=movies&fact=resolution&bucket=unchecked"
	if b := r.owner.call("GET", fileList, "", 200); string(b) != `{"files":[]}`+"\n" {
		t.Fatalf("empty file list %s", b)
	}
	r.owner.call("GET", fileList+"&after=-1", "", 400)
	r.owner.call("GET", "/api/v1/library/stats?kind=music&fact=audio_channels&bucket=1.0", "", 200)
	r.owner.call("GET", "/api/v1/library/stats?kind=music&fact=audio_codec&bucket=No%20Such", "", 400)
	r.ana.call("GET", fileList, "", 403)
	const check = "/api/v1/library/stats/check"
	if b := r.owner.call("POST", check, `{"file_ids":[99999]}`, 200); string(b) != `{"files":[]}`+"\n" {
		t.Fatalf("check %s", b)
	}
	r.owner.call("POST", check, `{"file_ids":[]}`, 400)
	r.ana.call("POST", check, `{"file_ids":[1]}`, 403)
	r.ana.call("GET", "/api/v1/library/stats", "", 403)
	r.ana.call("GET", "/api/v1/library/stats/watched", "", 403)
	r.ana.call("GET", "/api/v1/settings/watch-history", "", 403)
	r.ana.call("PUT", "/api/v1/settings/watch-history", `{"enabled":true}`, 403)

	if b := r.owner.call("GET", "/api/v1/settings/watch-history", "", 200); string(b) != `{"enabled":false}`+"\n" {
		t.Fatalf("default %s", b)
	}
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{}`, 400)
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{"enabled":true}`, 200)
	var sum mediaservers.WatchedSummary
	if err := json.Unmarshal(r.owner.call("GET", "/api/v1/library/stats/watched", "", 200), &sum); err != nil || !sum.Enabled || sum.People == nil {
		t.Fatalf("watched %+v %v", sum, err)
	}
	r.owner.call("PUT", "/api/v1/settings/watch-history", `{"enabled":false}`, 200)
}
