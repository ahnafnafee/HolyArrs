package arrapi

import (
	"context"
	"encoding/json"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func BenchmarkHistoryIncludeMovie250(b *testing.B) {
	r := newPhoneRig(b)
	for range 250 {
		movie := r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, metadata_source, why_added, state, keep_up_to_date)
			VALUES (?, '{}', ?, '{}', 'movie', 'A Movie', 'a movie', 2020, '{}', 'tmdb', 'import', 'active', 1)`, pinStamp, pinStamp)
		e := domain.Event{Kind: "download_sent", TitleID: &movie, Summary: "Sent", Data: map[string]any{"release": "A.Movie.2020.1080p.BluRay-GRP"}}
		if err := r.st.AddEvent(context.Background(), &e); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if st, body := r.call("radarr", "GET", "history?pageSize=250&includeMovie=true", ""); st != 200 {
			b.Fatalf("%d %s", st, body)
		}
	}
}

// Each row gets its own movie when they are read in one batch.
func TestHistoryIncludeMovieMatchesRows(t *testing.T) {
	r := newPhoneRig(t)
	for range 3 {
		movie := r.exec(`INSERT INTO titles (created_at, created_by, updated_at, updated_by, kind, name, sort_name, year, source_ids, metadata_source, why_added, state, keep_up_to_date)
			VALUES (?, '{}', ?, '{}', 'movie', 'A Movie', 'a movie', 2020, '{}', 'tmdb', 'import', 'active', 1)`, pinStamp, pinStamp)
		e := domain.Event{Kind: "download_sent", TitleID: &movie, Summary: "Sent", Data: map[string]any{"release": "A.Movie.2020.1080p.BluRay-GRP"}}
		if err := r.st.AddEvent(context.Background(), &e); err != nil {
			t.Fatal(err)
		}
	}
	st, body := r.call("radarr", "GET", "history?pageSize=10&includeMovie=true", "")
	if st != 200 {
		t.Fatalf("%d %s", st, body)
	}
	var got struct {
		Records []struct {
			MovieID int64 `json:"movieId"`
			Movie   *struct {
				ID int64 `json:"id"`
			} `json:"movie"`
		} `json:"records"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 {
		t.Fatalf("want 3 rows, got %d", len(got.Records))
	}
	for _, x := range got.Records {
		if x.Movie == nil || x.Movie.ID != x.MovieID {
			t.Fatalf("row for movie %d got movie %+v", x.MovieID, x.Movie)
		}
	}
}
