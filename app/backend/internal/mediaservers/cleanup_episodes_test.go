package mediaservers

import (
	"context"
	"database/sql"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// episodeSnap is a snapshot with one show of three episodes with files and
// a movie, for the pure checks of episode rules.
func episodeSnap(now time.Time) *cleanupSnap {
	old, recent := now.AddDate(0, 0, -40), now.AddDate(0, 0, -5)
	ana, bo := watchAccount{1, "ana"}, watchAccount{1, "bo"}
	added := now.AddDate(0, 0, -100)
	s := &cleanupSnap{
		watchOn: true,
		titles: []mediafiles.CleanupCandidate{
			{ID: 5, Kind: "show", Name: "Station 19", Bytes: 30, AddedAt: added, Folders: []int64{3}, Episodes: [][2]int{{1, 1}, {1, 2}, {1, 3}}},
			{ID: 1, Kind: "movie", Name: "A movie", Bytes: 10, AddedAt: added, Folders: []int64{1}},
		},
		episodes: map[int64][]mediafiles.CleanupEpisode{
			5: {{ItemID: 51, Season: 1, Episode: 1, Bytes: 10}, {ItemID: 52, Season: 1, Episode: 2, Bytes: 10}, {ItemID: 53, Season: 1, Episode: 3, Bytes: 10}},
		},
		people: []watchAccount{ana, bo},
		seen: map[watchAccount]map[seenKey]time.Time{
			ana: {{5, 1, 1}: old, {5, 1, 2}: old, {title: 1}: old},
			bo:  {{5, 1, 1}: old, {5, 1, 2}: recent, {title: 1}: old},
		},
		lastSeen:    map[int64]time.Time{5: recent, 1: old},
		askers:      map[int64][]int64{},
		askerAccts:  map[int64][]watchAccount{},
		openAsk:     map[int64]bool{},
		downloading: map[int64]bool{},
		folderCount: map[int64]int{1: 1, 3: 1},
	}
	return s
}

func pickedEpisodes(r CleanupRule, s *cleanupSnap, now time.Time) []int64 {
	got := []int64{}
	for _, m := range evaluate(r, s, now) {
		if m.Skip == "" {
			got = append(got, m.EpisodeID)
		}
	}
	slices.Sort(got)
	return got
}

// An episode rule picks a show's episodes, never the show: finished by the
// chosen people at least N days ago, past the newest N, or both.
func TestCleanupEpisodeConditions(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ep := func(k CleanupConditions) CleanupRule {
		return CleanupRule{Kind: "show", AppliesTo: "episodes", Conditions: k}
	}
	for _, c := range []struct {
		name string
		rule CleanupRule
		want []int64
	}{
		{"finished by everyone 30 days ago", ep(CleanupConditions{FinishedBy: &FinishedBy{Days: 30}}), []int64{51}},
		{"finished by ana 30 days ago", ep(CleanupConditions{FinishedBy: &FinishedBy{People: []string{"1:ana"}, Days: 30}}), []int64{51, 52}},
		{"finished by everyone, no wait", ep(CleanupConditions{FinishedBy: &FinishedBy{Days: 0}}), []int64{51, 52}},
		// Someone named the watch history no longer has finished nothing.
		{"finished by ana and someone gone", ep(CleanupConditions{FinishedBy: &FinishedBy{People: []string{"1:ana", "1:gone"}, Days: 30}}), []int64{}},
		{"keep the newest 1", ep(CleanupConditions{KeepNewest: intp(1)}), []int64{51, 52}},
		{"keep the newest 3", ep(CleanupConditions{KeepNewest: intp(3)}), []int64{}},
		{"keep the newest 2 and finished by ana", ep(CleanupConditions{KeepNewest: intp(2), FinishedBy: &FinishedBy{People: []string{"1:ana"}, Days: 30}}), []int64{51}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := episodeSnap(now)
			if got := pickedEpisodes(c.rule, s, now); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for _, m := range evaluate(c.rule, s, now) {
				if m.TitleID != 5 || m.Kind != "show" || m.Name != "Station 19" || m.Bytes != 10 || m.Season != 1 || m.Episode == 0 {
					t.Fatalf("match %+v", m)
				}
			}
		})
	}
	// The newest are by season and episode, not by the order the files came.
	s := episodeSnap(now)
	s.episodes[5] = []mediafiles.CleanupEpisode{{ItemID: 61, Season: 2, Episode: 1}, {ItemID: 51, Season: 1, Episode: 1}, {ItemID: 52, Season: 1, Episode: 10}}
	if got := pickedEpisodes(ep(CleanupConditions{KeepNewest: intp(1)}), s, now); !reflect.DeepEqual(got, []int64{51, 52}) {
		t.Fatalf("newest by numbers: %v", got)
	}
}

// Someone who asked for the show must have watched an episode too, as for a
// whole title; and the show's own reasons to be left alone hold for each of
// its episodes, a protected file for its own episode.
func TestCleanupEpisodeSkips(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	finished := CleanupRule{Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{FinishedBy: &FinishedBy{People: []string{"1:ana"}, Days: 30}}}
	s := episodeSnap(now)
	s.askers[5] = []int64{9}
	s.askerAccts[9] = []watchAccount{{1, "kid"}}
	if got := pickedEpisodes(finished, s, now); len(got) != 0 {
		t.Fatalf("an asker who has not watched: %v", got)
	}
	s.askerAccts[9] = []watchAccount{{1, "bo"}}
	if got := pickedEpisodes(finished, s, now); !reflect.DeepEqual(got, []int64{51, 52}) {
		t.Fatalf("an asker who watched: %v", got)
	}
	newest := CleanupRule{Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{KeepNewest: intp(1)}}
	for _, c := range []struct {
		name string
		set  func(s *cleanupSnap)
		want map[int64]string
	}{
		{"keep", func(s *cleanupSnap) { s.titles[0].Keep = true }, map[int64]string{51: "keep", 52: "keep"}},
		{"downloading", func(s *cleanupSnap) { s.downloading[5] = true }, map[int64]string{51: "downloading", 52: "downloading"}},
		{"asked", func(s *cleanupSnap) { s.openAsk[5] = true }, map[int64]string{51: "asked_not_available", 52: "asked_not_available"}},
		{"protected", func(s *cleanupSnap) { s.episodes[5][1].Protected = true }, map[int64]string{51: "", 52: "protected"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := episodeSnap(now)
			c.set(s)
			got := map[int64]string{}
			for _, m := range evaluate(newest, s, now) {
				got[m.EpisodeID] = m.Skip
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestCheckEpisodeRule(t *testing.T) {
	ok := CleanupRule{Name: "r", Kind: "show", AppliesTo: "episodes", State: "preview", GraceDays: 7, Conditions: CleanupConditions{KeepNewest: intp(5)}}
	if err := CheckRule(ok, false); err != nil {
		t.Fatalf("keep the newest needs no watch history: %v", err)
	}
	for _, c := range []struct {
		name string
		set  func(r *CleanupRule)
	}{
		{"movies", func(r *CleanupRule) { r.Kind = "movie" }},
		{"unknown scope", func(r *CleanupRule) { r.AppliesTo = "seasons" }},
		{"no newest", func(r *CleanupRule) { r.Conditions.KeepNewest = intp(0) }},
		{"too many newest", func(r *CleanupRule) { r.Conditions.KeepNewest = intp(1001) }},
		{"last watched", func(r *CleanupRule) { r.Conditions.LastWatchedDays = intp(30) }},
		{"added unwatched", func(r *CleanupRule) { r.Conditions.AddedUnwatchedDays = intp(30) }},
		{"asked by", func(r *CleanupRule) { r.Conditions.AskedBy = []int64{7} }},
		{"collection", func(r *CleanupRule) { r.Conditions.InCollection = "Old" }},
		{"never add", func(r *CleanupRule) { r.NeverAdd = true }},
		{"plex label", func(r *CleanupRule) { r.PlexLabel = true }},
		{"watch off", func(r *CleanupRule) { r.Conditions.FinishedBy = &FinishedBy{Days: 30} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := ok
			c.set(&r)
			if err := CheckRule(r, false); err == nil {
				t.Fatal("saved")
			}
		})
	}
	whole := CleanupRule{Name: "r", Kind: "show", AppliesTo: "titles", State: "preview", Conditions: CleanupConditions{KeepNewest: intp(5)}}
	if err := CheckRule(whole, true); err == nil {
		t.Fatal("keep the newest is for episode rules")
	}
}

// withEpisodes gives a show one present file per episode and returns the
// episodes' ids.
func withEpisodes(t *testing.T, w *world, show int64, size int64, eps ...[2]int) []int64 {
	t.Helper()
	var ids []int64
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		var pr, lf int64
		_ = tx.QueryRow("SELECT id FROM pick_rules LIMIT 1").Scan(&pr)
		_ = tx.QueryRow("SELECT id FROM library_folders LIMIT 1").Scan(&lf)
		v := &mediafiles.Version{TitleID: show, Label: "HD", PickRulesID: pr, LibraryFolderID: lf, FolderName: "s", IsMain: true}
		if _, err := database.Insert(tx, "versions", v, domain.System); err != nil {
			return err
		}
		for _, e := range eps {
			season, episode := e[0], e[1]
			it := &mediafiles.Item{TitleID: show, Kind: "episode", Numbers: mediafiles.Numbers{Season: &season, Episode: &episode}, KeepUpToDate: true, SourceIDs: map[string]string{}}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			path := "s/S" + strconv.Itoa(season) + "E" + strconv.Itoa(episode) + ".mkv"
			f := &mediafiles.File{SlotIDs: []int64{}, VersionID: v.ID, RelativePath: path, Size: size, Languages: []string{}, MediaInfo: map[string]any{},
				Origin: "imported", PlacedBy: "none", Role: "main", State: "present"}
			if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
				return err
			}
			sl := &mediafiles.Slot{ItemID: it.ID, VersionID: v.ID, State: "in_library", FileID: &f.ID}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
			ids = append(ids, it.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

type episodeCall struct {
	title int64
	ids   []int64
	c     library.RemoveChoice
	apply bool
}

// episodeWorld is cleanupWorld with a show of four episodes with files, and
// a stand-in for deleting episodes.
func episodeWorld(t *testing.T) (*world, int64, []int64, *Cleanup, *[]episodeCall) {
	t.Helper()
	w, _, c, _ := cleanupWorld(t, 0)
	var show int64
	if err := w.s.Read().QueryRow("SELECT id FROM titles WHERE kind = 'show'").Scan(&show); err != nil {
		t.Fatal(err)
	}
	ids := withEpisodes(t, w, show, 1000, [2]int{1, 1}, [2]int{1, 2}, [2]int{1, 3}, [2]int{1, 4})
	backdate(t, w)
	var calls []episodeCall
	c.RemoveEpisodes = func(_ context.Context, title int64, sc library.RemoveScope, ch library.RemoveChoice, apply bool, _ domain.Actor) (library.RemovePlan, error) {
		calls = append(calls, episodeCall{title, slices.Sorted(slices.Values(sc.EpisodeIDs)), ch, apply})
		if apply {
			err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
				for _, id := range sc.EpisodeIDs {
					if _, err := tx.Exec("UPDATE files SET state = 'gone' WHERE id = (SELECT file_id FROM slots WHERE item_id = ?)", id); err != nil {
						return err
					}
				}
				return nil
			})
			return library.RemovePlan{TitleID: title, Scope: "episodes", Applied: true}, err
		}
		p := library.RemovePlan{TitleID: title, Scope: "episodes"}
		for _, id := range sc.EpisodeIDs {
			var f int64
			if w.s.Read().QueryRow("SELECT file_id FROM slots WHERE item_id = ?", id).Scan(&f) == nil {
				p.Held = append(p.Held, library.RemoveFile{FileID: f})
			}
		}
		return p, nil
	}
	return w, show, ids, c, &calls
}

// An episode rule marks the old episodes Leaving soon, lists them there
// under their show, and once the wait is over deletes them with one call
// per show, which keeps the show and its newest episodes.
func TestCleanupEpisodeRunMarksWaitsThenDeletes(t *testing.T) {
	w, show, ids, c, calls := episodeWorld(t)
	ctx := context.Background()
	saveRule(t, w, CleanupRule{Kind: "show", AppliesTo: "episodes", GraceDays: 3, Conditions: CleanupConditions{KeepNewest: intp(2)}})
	res, err := c.Run(ctx, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if res.Marked != 2 || res.Removed != 0 || len(*calls) != 0 {
		t.Fatalf("first run: %+v, calls %v", res, *calls)
	}
	marks, err := listEpisodeMarks(ctx, w.s.Read())
	if err != nil {
		t.Fatal(err)
	}
	if len(marks) != 2 || marks[ids[0]].TitleID != show || marks[ids[1]].Bytes != 1000 || marks[ids[0]].LeavesAt.Sub(marks[ids[0]].MarkedAt) != 72*time.Hour ||
		!reflect.DeepEqual(marks[ids[0]].Why, []string{"keep_newest"}) {
		t.Fatalf("marks %+v", marks)
	}
	do := cleanupMux(w, c)
	adult := &webserver.Caller{UserID: 7, Role: webserver.RoleMember}
	body := do(adult, "GET", "/api/v1/library/leaving-soon", "").Body.String()
	if !strings.Contains(body, `"titles":[]`) || !strings.Contains(body, `"name":"Severance"`) || !strings.Contains(body, `"title_id":`+strconv.FormatInt(show, 10)) ||
		!strings.Contains(body, `"episode_id":`+strconv.FormatInt(ids[0], 10)+`,"season":1,"episode":1,`) || strings.Contains(body, `"episode":3`) {
		t.Fatalf("leaving soon: %s", body)
	}
	if res, _ = c.Run(ctx, domain.System); res.Marked != 0 || res.Removed != 0 {
		t.Fatalf("second run: %+v", res)
	}
	c.Now = func() time.Time { return time.Now().AddDate(0, 0, 4) }
	if res, err = c.Run(ctx, domain.System); err != nil || res.RemovedEpisodes != 2 || res.Removed != 0 {
		t.Fatalf("after the wait: %+v %v", res, err)
	}
	// One plan, then one delete for the show.
	if len(*calls) != 2 || (*calls)[0].apply {
		t.Fatalf("calls %+v", *calls)
	}
	if got := (*calls)[1]; got.title != show || !reflect.DeepEqual(got.ids, ids[:2]) || !got.apply || !got.c.DeleteFiles || got.c.NeverAdd {
		t.Fatalf("remove call %+v", got)
	}
	if marks, _ = listEpisodeMarks(ctx, w.s.Read()); len(marks) != 0 {
		t.Fatalf("marks left: %v", marks)
	}
	// The two newest are still there, so the next run picks nothing.
	if res, _ = c.Run(ctx, domain.System); res.Marked != 0 || res.RemovedEpisodes != 0 {
		t.Fatalf("after deleting: %+v", res)
	}
}

// Keep on the show, or the rule going off, takes its episodes off the
// Leaving soon list at once.
func TestCleanupEpisodeUnmarks(t *testing.T) {
	w, show, _, c, _ := episodeWorld(t)
	ctx := context.Background()
	rule := saveRule(t, w, CleanupRule{Kind: "show", AppliesTo: "episodes", GraceDays: 7, Conditions: CleanupConditions{KeepNewest: intp(1)}})
	if res, _ := c.Run(ctx, domain.System); res.Marked != 3 {
		t.Fatalf("not marked: %+v", res)
	}
	do := cleanupMux(w, c)
	if rec := do(nil, "PUT", "/api/v1/titles/"+strconv.FormatInt(show, 10)+"/keep", `{"keep":true}`); rec.Code != 200 {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body)
	}
	if marks, _ := listEpisodeMarks(ctx, w.s.Read()); len(marks) != 0 {
		t.Fatalf("Keep left marks: %v", marks)
	}
	if rec := do(nil, "PUT", "/api/v1/titles/"+strconv.FormatInt(show, 10)+"/keep", `{"keep":false}`); rec.Code != 200 {
		t.Fatalf("unkeep: %d", rec.Code)
	}
	if res, _ := c.Run(ctx, domain.System); res.Marked != 3 {
		t.Fatalf("not marked again: %+v", res)
	}
	rule.State = "off"
	if err := updateCleanupRule(ctx, w.s, &rule, domain.System); err != nil {
		t.Fatal(err)
	}
	if marks, _ := listEpisodeMarks(ctx, w.s.Read()); len(marks) != 0 {
		t.Fatalf("off rule left marks: %v", marks)
	}
}

// A preview of an episode rule lists the episodes, each show's delete plan
// on its first episode, and judges too wide against the episodes it looks
// at; Keep the newest leaves each show its newest, so it is never too wide.
func TestCleanupEpisodePreview(t *testing.T) {
	w, show, ids, c, calls := episodeWorld(t)
	ctx := context.Background()
	out, err := c.Preview(ctx, CleanupRule{Name: "p", Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{KeepNewest: intp(3)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Matches) != 1 || out.Matches[0].EpisodeID != ids[0] || out.Matches[0].Plan == nil || out.FolderTitles != 4 || out.TooWide || out.Bytes != 1000 {
		t.Fatalf("preview %+v", out)
	}
	if len(*calls) != 1 || (*calls)[0].apply || (*calls)[0].title != show {
		t.Fatalf("plan calls %+v", *calls)
	}
	out, _ = c.Preview(ctx, CleanupRule{Name: "p", Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{KeepNewest: intp(1)}})
	if len(out.Matches) != 3 || out.Matches[0].Plan == nil || out.Matches[1].Plan != nil || out.TooWide {
		t.Fatalf("keep the newest 1: %+v", out)
	}
	for e := 1; e <= 3; e++ {
		seen(t, w, "Plex", "22", "ana", show, 1, e)
	}
	markWatchRead(t, w, time.Now())
	out, _ = c.Preview(ctx, CleanupRule{Name: "p", Kind: "show", AppliesTo: "episodes", Conditions: CleanupConditions{FinishedBy: &FinishedBy{Days: 0}}})
	if len(out.Matches) != 3 || !out.TooWide {
		t.Fatalf("finished by everyone: %+v", out)
	}
}
