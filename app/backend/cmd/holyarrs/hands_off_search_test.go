package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// An app that adds through the old apps' API and asks for a search gets one
// in hands-off mode too, for a movie and for a show.
func TestHandsOffOldAppAddSearches(t *testing.T) {
	t.Parallel()
	f := newOldAppFix(t)
	f.turnOn()
	if st, body := f.session("PUT", "/api/v1/settings/hands-off", `{"on":true}`); st != 200 {
		t.Fatalf("hands-off %d %s", st, body)
	}
	profile := num(arrList(t, "profiles", f.arrOK(f.sonarrKey, "GET", "/sonarr/api/v3/qualityProfile", "", 200), -1)[0].(map[string]any)["id"])
	f.arrOK(f.radarrKey, "POST", "/radarr/api/v3/movie", fmt.Sprintf(`{"title":"Dune: Part Two","tmdbId":693134,"qualityProfileId":%d,"rootFolderPath":%q,
		"monitored":true,"addOptions":{"searchForMovie":true}}`, profile, f.movieDir), 201)
	f.arrOK(f.sonarrKey, "POST", "/sonarr/api/v3/series", fmt.Sprintf(`{"tvdbId":200,"title":"Lab Show","qualityProfileId":%d,"rootFolderPath":%q,
		"seasons":[{"seasonNumber":1,"monitored":true}],"monitored":true,"addOptions":{"searchForMissingEpisodes":true}}`, profile, f.showDir), 201)

	q := f.lib.Queue
	q.SetGate(f.pc)
	f.lib.Metadata = metadata.Lab()
	f.lib.Register(q)
	for _, kind := range []string{library.KindSearchSlot, jobs.KindSearchSeason} {
		q.Handle(kind, func(context.Context, *jobs.Run) error { return nil })
	}
	if err := q.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	for _, kind := range []string{library.KindSearchSlot, jobs.KindSearchSeason} {
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if js := f.jobs(kind); len(js) > 0 && js[0].State == "done" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("no %s ran; scans %+v", kind, f.jobs(library.KindScanTitle))
			}
		}
	}
}
