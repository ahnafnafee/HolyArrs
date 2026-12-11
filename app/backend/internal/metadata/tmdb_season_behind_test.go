package metadata

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The metadata server answers a season from its stored copy and renews it in
// the background, so a refresh that gets fewer episodes than the show lists
// asks once more (#1642).
func TestShowRefreshAsksAgainForASeasonBehind(t *testing.T) {
	was := seasonRecheck
	seasonRecheck = time.Millisecond
	defer func() { seasonRecheck = was }()

	ep := func(n int) string {
		return fmt.Sprintf(`{"id":%d,"season_number":1,"episode_number":%d,"name":"E"}`, 100+n, n)
	}
	asks := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/season/1") {
			fmt.Fprint(w, `{"id":7,"name":"S","seasons":[{"season_number":1,"episode_count":2}]}`)
			return
		}
		asks++
		if asks == 1 {
			fmt.Fprintf(w, `{"episodes":[%s]}`, ep(1))
			return
		}
		fmt.Fprintf(w, `{"episodes":[%s,%s]}`, ep(1), ep(2))
	}))
	defer srv.Close()
	client := func() *TMDB {
		asks = 0
		return &TMDB{Route: func(context.Context) TMDBRoute {
			return TMDBRoute{Base: srv.URL, HTTP: srv.Client(), Access: func(context.Context) (string, error) { return "t", nil }}
		}}
	}

	sh, err := client().Show(NoCache(context.Background()), "tmdb:7")
	if err != nil || len(sh.Episodes) != 2 || asks != 2 {
		t.Fatalf("refresh: episodes %d, asks %d, %v", len(sh.Episodes), asks, err)
	}
	// A page read is not a refresh: it takes the first answer.
	sh, err = client().Show(context.Background(), "tmdb:7")
	if err != nil || len(sh.Episodes) != 1 || asks != 1 {
		t.Fatalf("page: episodes %d, asks %d, %v", len(sh.Episodes), asks, err)
	}
}
