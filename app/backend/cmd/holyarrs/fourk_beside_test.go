package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

// 4K rules that take 1080p until a 4K release is out never fetch it a second
// time for a title with another copy, whichever request came first; a title
// with only the 4K copy still gets it. The Source has a 1080p release, an
// English 4K one and a French 4K one, as each case says.
func TestFourKRequestFetchesLowerStepOnce(t *testing.T) {
	t.Parallel()
	const hd, uhd, fr = "Dune.Part.Two.2024.1080p.WEB.H264-GROUP", "Dune.Part.Two.2024.2160p.WEB.HDR.H265-GROUP", "Dune.Part.Two.2024.FRENCH.2160p.WEB.HDR.H265-GROUP"
	for name, tc := range map[string]struct {
		asks   []string
		both   bool
		french bool
		offer  []string
		want   []string
	}{
		"a 1080p request, then 4K":               {asks: []string{"", "4k"}, offer: []string{hd}, want: []string{"main: " + hd}},
		"a 4K request, then 1080p":               {asks: []string{"4k", ""}, offer: []string{hd}, want: []string{"main: " + hd}},
		"a new 4K request with both copies on":   {asks: []string{"4k"}, both: true, offer: []string{hd}, want: []string{"main: " + hd}},
		"a new 1080p request with both on":       {asks: []string{""}, both: true, offer: []string{hd}, want: []string{"main: " + hd}},
		"a 4K request alone":                     {asks: []string{"4k"}, offer: []string{hd}, want: []string{"4K: " + hd}},
		"both, with a 4K release out":            {asks: []string{"", "4k"}, offer: []string{hd, uhd}, want: []string{"4K: " + uhd, "main: " + hd}},
		"both, 4K rules that ask for French":     {asks: []string{"", "4k"}, french: true, offer: []string{hd, uhd}, want: []string{"main: " + hd}},
		"both, French rules and a French 4K out": {asks: []string{"", "4k"}, french: true, offer: []string{hd, uhd, fr}, want: []string{"4K: " + fr, "main: " + hd}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newAskRig(t)
			ctx := context.Background()
			body := mediafiles.FourK()
			for i, s := range body.Steps {
				if s.Quality == "1080p_web" {
					body.Steps[i].Allowed = true
				}
			}
			if tc.french {
				body.Language.Wanted, body.Language.OriginalOK = []string{"fr"}, false
			}
			p, err := library.CreatePickRules(ctx, r.st, library.PickRulesInput{Name: "4K or 1080p", Kinds: []string{"movie", "show"}, Body: body}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			set, err := requests.ReadSettings(ctx, r.st.Read())
			if err != nil {
				t.Fatal(err)
			}
			set.FourKPickRulesID = p.ID
			if err := requests.SaveSettings(ctx, r.st, set, domain.System); err != nil {
				t.Fatal(err)
			}
			if tc.both {
				d := library.BuiltInTitleDefaults()
				d.Movie.FourK = true
				if err := library.SetTitleDefaults(ctx, r.st, d, nil, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			for i, q := range tc.asks {
				who := []*signedIn{r.ana, r.bo}[i]
				a := askOf(t, who.call("POST", "/api/v1/asks", `{"id":"tmdb:693134","quality":"`+q+`"}`, 201))
				r.owner.call("POST", "/api/v1/asks/"+itoa(a.ID)+"/approve", "{}", 200)
			}
			if got := fetchedByCopy(t, r.st, tc.offer); !slices.Equal(got, tc.want) {
				t.Errorf("fetched %q, want %q", got, tc.want)
			}
		})
	}
}

// fetchedByCopy searches every wanted copy against a Source with these
// Releases and says which copy ("4K" or "main") took which.
func fetchedByCopy(t *testing.T, st *database.Store, offer []string) []string {
	t.Helper()
	feed := `<?xml version="1.0"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>`
	for _, n := range offer {
		feed += "<item><title>" + n + "</title><guid>" + n + "</guid><link>http://127.0.0.1/" + n + `.torrent</link><size>20000000000</size>
			<torznab:attr name="category" value="2000"/><torznab:attr name="seeders" value="50"/></item>`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(`<caps><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q"/></searching><categories><category id="2000" name="Movies"/></categories></caps>`))
			return
		}
		_, _ = w.Write([]byte(feed + "</channel></rss>"))
	}))
	defer srv.Close()
	ctx := context.Background()
	if err := st.Write(ctx, func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "sources", &domain.Source{Name: "Lab", Protocol: "torrent", Format: "torznab", URL: srv.URL + "/api", AllowLocal: true,
			UseFor: domain.SourceUse{AutoSearch: true, HandSearch: true}, Kinds: []string{"movie"}, Categories: map[string][]int{"movie": {2000}},
			Priority: 25, State: "enabled", Extra: map[string]string{}}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	slots, err := database.Select[mediafiles.Slot](ctx, st.Read(), "slots", "1=1 ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	q := jobs.New(st, jobs.Options{Workers: 1, PollInterval: 5 * time.Millisecond})
	q.Handle(jobs.KindSearchSlot, (&sources.Searcher{Store: st}).Handle)
	ids := []int64{}
	for _, sl := range slots {
		id, _, err := q.Enqueue(ctx, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: sl.ID}, nil, "fourk-beside-"+itoa(sl.ID), domain.System)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := q.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer q.Stop()
	for _, id := range ids {
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var j domain.Job
			if err := database.Get(ctx, st.Read(), "jobs", id, &j); err != nil {
				t.Fatal(err)
			}
			if j.State == "done" {
				break
			}
			if j.State == "failed" || time.Now().After(deadline) {
				t.Fatalf("search job %s: %+v", j.State, j.Error)
			}
		}
	}
	rows, err := st.Read().Query(`SELECT CASE v.four_k WHEN 1 THEN '4K' ELSE 'main' END || ': ' || r.name FROM slots s
		JOIN versions v ON v.id = s.version_id JOIN releases r ON r.id = s.chosen_release_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.TrimSpace(s))
	}
	slices.Sort(out)
	return out
}
