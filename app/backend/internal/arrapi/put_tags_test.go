package arrapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPutSeriesAndMovieUpdateTags(t *testing.T) {
	r := newPinRig(t)
	show, _ := r.show("Tagged Show", "501", true, 1, func(int) string { return pinDay(-3) })
	movie := r.movie("Tagged Movie", "601", 1)
	rad := Radarr(Deps{Store: r.st, Now: func() time.Time { return pinClock }})

	mkTag := func(label string) int64 {
		st, b := r.send("POST", "tag", `{"label":"`+label+`"}`)
		if st != 201 {
			t.Fatalf("create tag %s: %d %s", label, st, b)
		}
		var tg tag
		_ = json.Unmarshal(b, &tg)
		return tg.ID
	}
	a, b := mkTag("alpha"), mkTag("beta")

	// Series PUT: set tags, omit tags (preserve), clear tags.
	if st, body := r.send("PUT", fmt.Sprintf("series/%d", show), fmt.Sprintf(`{"tags":[%d,%d]}`, a, b)); st != 202 {
		t.Fatalf("put series tags: %d %s", st, body)
	}
	st, body := r.get(fmt.Sprintf("series/%d", show))
	var out struct{ Tags []int64 }
	if st != 200 || json.Unmarshal(body, &out) != nil || !slices.Equal(out.Tags, []int64{a, b}) {
		t.Fatalf("series tags after set: %d %s", st, body)
	}
	if st, body := r.send("PUT", fmt.Sprintf("series/%d", show), `{}`); st != 202 {
		t.Fatalf("put series omit tags: %d %s", st, body)
	}
	st, body = r.get(fmt.Sprintf("series/%d", show))
	if st != 200 || json.Unmarshal(body, &out) != nil || !slices.Equal(out.Tags, []int64{a, b}) {
		t.Fatalf("series tags after omit: %d %s", st, body)
	}
	if st, body := r.send("PUT", fmt.Sprintf("series/%d", show), `{"tags":[]}`); st != 202 {
		t.Fatalf("put series clear tags: %d %s", st, body)
	}
	st, body = r.get(fmt.Sprintf("series/%d", show))
	if st != 200 || json.Unmarshal(body, &out) != nil || len(out.Tags) != 0 {
		t.Fatalf("series tags after clear: %d %s", st, body)
	}

	// Bulk editor replace with an empty list clears too (same nil-list bug).
	r.send("PUT", fmt.Sprintf("series/%d", show), fmt.Sprintf(`{"tags":[%d]}`, a))
	if st, body := r.send("PUT", "series/editor", fmt.Sprintf(`{"seriesIds":[%d],"tags":[],"applyTags":"replace"}`, show)); st != 202 {
		t.Fatalf("editor replace empty: %d %s", st, body)
	}
	st, body = r.get(fmt.Sprintf("series/%d", show))
	if st != 200 || json.Unmarshal(body, &out) != nil || len(out.Tags) != 0 {
		t.Fatalf("series tags after editor clear: %d %s", st, body)
	}

	// Movie PUT: set tags, omit tags (preserve), clear tags.
	doRad := func(method, path, payload string) (int, []byte) {
		req := httptest.NewRequest(method, "/radarr/api/v3/"+path, strings.NewReader(payload))
		rec := httptest.NewRecorder()
		rad.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}
	if st, body := doRad("PUT", fmt.Sprintf("movie/%d", movie), fmt.Sprintf(`{"tags":[%d,%d]}`, a, b)); st != 202 {
		t.Fatalf("put movie tags: %d %s", st, body)
	}
	st, body = doRad("GET", fmt.Sprintf("movie/%d", movie), "")
	if st != 200 || json.Unmarshal(body, &out) != nil || !slices.Equal(out.Tags, []int64{a, b}) {
		t.Fatalf("movie tags after set: %d %s", st, body)
	}
	if st, body := doRad("PUT", fmt.Sprintf("movie/%d", movie), `{}`); st != 202 {
		t.Fatalf("put movie omit tags: %d %s", st, body)
	}
	st, body = doRad("GET", fmt.Sprintf("movie/%d", movie), "")
	if st != 200 || json.Unmarshal(body, &out) != nil || !slices.Equal(out.Tags, []int64{a, b}) {
		t.Fatalf("movie tags after omit: %d %s", st, body)
	}
	if st, body := doRad("PUT", fmt.Sprintf("movie/%d", movie), `{"tags":[]}`); st != 202 {
		t.Fatalf("put movie clear tags: %d %s", st, body)
	}
	st, body = doRad("GET", fmt.Sprintf("movie/%d", movie), "")
	if st != 200 || json.Unmarshal(body, &out) != nil || len(out.Tags) != 0 {
		t.Fatalf("movie tags after clear: %d %s", st, body)
	}
}
