package downloads

import (
	"context"
	"testing"
	"time"
)

// One address failed, the other works: qBittorrent still sets has_other_announce_error (#1643).
const oneWorks = `[{"url":"** [DHT] **","tier":-1,"status":2},{"url":"https://a.example/k/announce","tier":0,"status":2},{"url":"https://b.example/k/announce","tier":0,"status":4,"msg":"stream truncated"}]`

// Every real tracker fails; only DHT (a pseudo row qBittorrent lists as working) answers.
const noneWorks = `[{"url":"** [DHT] **","tier":-1,"status":2},{"url":"udp://a.example:80","tier":0,"status":4},{"url":"udp://b.example:80","tier":1,"status":6}]`

func announceList(t *testing.T, trackers string, row string) (*manageFake, *Qbittorrent, string) {
	t.Helper()
	f, q := steerFake(t, "2.16.2")
	f.answers["torrents/info"] = `[` + row + `]`
	if trackers != "" {
		f.answers["torrents/trackers"] = trackers
	}
	js, err := q.ListAll(context.Background())
	if err != nil || len(js) != 1 {
		t.Fatalf("%v %v", js, err)
	}
	return f, q, js[0].TrackerProblem
}

const flagged = `{"hash":"` + steerA + `","state":"uploading","trackers_count":2,"tracker":"https://a.example/k/announce","has_other_announce_error":true}`

func TestAnnounceClearedWhileOneTrackerWorks(t *testing.T) {
	if _, _, got := announceList(t, oneWorks, flagged); got != "" {
		t.Fatalf("one tracker works: %q", got)
	}
}

func TestAnnounceKeptWhenNoRealTrackerWorks(t *testing.T) {
	// tracker is set even here on qBittorrent 5.3, so it cannot be the test.
	if _, _, got := announceList(t, noneWorks, flagged); got != "announce" {
		t.Fatalf("no tracker works: %q", got)
	}
}

func TestAnnounceKeptWhenTrackersUnreadable(t *testing.T) {
	if _, _, got := announceList(t, "", flagged); got != "announce" {
		t.Fatalf("unreadable trackers: %q", got)
	}
}

func TestAnnounceErrorsUntouched(t *testing.T) {
	// A tracker that answers with an error stays an error, and is not looked up.
	row := `{"hash":"` + steerA + `","state":"uploading","has_tracker_error":true,"has_other_announce_error":true}`
	f, _, got := announceList(t, oneWorks, row)
	if got != "error" || f.count("torrents/trackers") != 0 {
		t.Fatalf("%q, %d lookups", got, f.count("torrents/trackers"))
	}
}

func TestAnnounceAnswerReused(t *testing.T) {
	f, q, _ := announceList(t, oneWorks, flagged)
	for range 3 {
		js, err := q.ListAll(context.Background())
		if err != nil || js[0].TrackerProblem != "" {
			t.Fatalf("%v %v", js, err)
		}
	}
	if n := f.count("torrents/trackers"); n != 1 {
		t.Fatalf("%d lookups for four lists", n)
	}
}

func TestAnnounceLookupsCapped(t *testing.T) {
	f, q := steerFake(t, "2.16.2")
	f.answers["torrents/trackers"] = oneWorks
	rows := ""
	for i := range announceChecks + 5 {
		if i > 0 {
			rows += ","
		}
		rows += `{"hash":"` + string(rune('a'+i%26)) + steerA[1:len(steerA)-2] + string(rune('a'+i/26)) + `a","state":"uploading","has_other_announce_error":true}`
	}
	f.answers["torrents/info"] = `[` + rows + `]`
	js, err := q.ListAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	left := 0
	for _, j := range js {
		if j.TrackerProblem == "announce" {
			left++
		}
	}
	if f.count("torrents/trackers") != announceChecks || left != 5 {
		t.Fatalf("%d lookups, %d still flagged", f.count("torrents/trackers"), left)
	}
	if _, err := q.ListAll(context.Background()); err != nil || f.count("torrents/trackers") != announceChecks+5 {
		t.Fatalf("next list checks the rest: %d", f.count("torrents/trackers"))
	}
}

func TestAnnounceStaleAnswersDoNotFlicker(t *testing.T) {
	f, q := steerFake(t, "2.16.2")
	f.answers["torrents/trackers"] = oneWorks
	rows := ""
	for i := range announceChecks + 5 {
		if i > 0 {
			rows += ","
		}
		rows += `{"hash":"h` + string(rune('a'+i)) + `","state":"uploading","has_other_announce_error":true}`
	}
	f.answers["torrents/info"] = `[` + rows + `]`
	ctx := context.Background()
	q.ListAll(ctx)
	q.ListAll(ctx)
	q.annMu.Lock()
	for h, s := range q.ann {
		s.at = s.at.Add(-announceKeep - time.Minute)
		q.ann[h] = s
	}
	q.annMu.Unlock()
	delete(f.answers, "torrents/trackers") // rechecks now fail: the old answer stands
	js, err := q.ListAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range js {
		if j.TrackerProblem != "" {
			t.Fatalf("%s flickered back to %q", j.ID, j.TrackerProblem)
		}
	}
}
