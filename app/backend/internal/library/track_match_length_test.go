package library

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Rows and tracks are "disc.number seconds title"; 0 seconds is an unknown
// length. want is the place of the row behind each track, "-" for none.
func TestMatchTracksByLength(t *testing.T) {
	parse := func(s string) (disc, num, sec int, name string) {
		if _, err := fmt.Sscanf(s, "%d.%d %d", &disc, &num, &sec); err != nil {
			t.Fatal(s, err)
		}
		return disc, num, sec, strings.SplitN(s, " ", 3)[2]
	}
	for _, c := range []struct {
		name         string
		rows, tracks []string
		want         string
	}{
		{"another song at the number", []string{"1.1 200 Dawn", "1.2 180 Rain"}, []string{"1.1 200 Dawn", "1.2 300 Quiet Sea"}, "1.1|-"},
		{"another title for the song at the number", []string{"1.1 200 Dawn", "1.2 180 Rain"}, []string{"1.1 200 Dawn", "1.2 188 Regen"}, "1.1|1.2"},
		{"no length to compare", []string{"1.1 200 Dawn", "1.2 0 Rain"}, []string{"1.1 0 Morgenrot", "1.2 300 Regen"}, "1.1|1.2"},
		{"the same title in another length", []string{"1.1 200 Dawn"}, []string{"1.1 100 Quiet Sea", "1.2 260 Dawn"}, "-|1.1"},
		{"one song becomes stereo and mono", []string{"1.1 200 Dawn", "1.2 180 Rain"},
			[]string{"1.1 100 Overture", "1.2 209 Dawn", "2.1 201 Dawn", "2.2 180 Rain"}, "-|-|1.1|1.2"},
		{"stereo and mono become one", []string{"1.1 209 Dawn", "1.2 180 Rain", "2.1 201 Dawn"}, []string{"1.1 180 Rain", "1.2 200 Dawn"}, "1.2|2.1"},
		{"a title used twice stays at its number", []string{"1.1 200 Dawn"}, []string{"1.1 260 Dawn", "2.1 200 Dawn"}, "1.1|-"},
		{"the title goes before a number of the same length", []string{"1.1 200 Dawn"}, []string{"1.1 200 Quiet Sea", "2.1 260 Dawn"}, "-|1.1"},
		{"an unknown length goes after a close one", []string{"1.1 200 Dawn"}, []string{"1.2 0 Dawn", "2.2 201 Dawn"}, "-|1.1"},
		{"a repeated title without lengths goes in order", []string{"1.1 0 Intro", "1.3 0 Intro"}, []string{"1.2 0 Intro", "1.4 0 Intro", "1.6 0 Intro"}, "1.1|1.3|-"},
	} {
		t.Run(c.name, func(t *testing.T) {
			items, list := []mediafiles.Item{}, []domain.PressingTrack{}
			for i, r := range c.rows {
				disc, num, sec, name := parse(r)
				it := matchRow(i+1, "a"+r, name, disc, num, false)
				ms := sec * 1000
				it.LengthMS = &ms
				items = append(items, it)
			}
			slices.Reverse(items) // the rows' ids need not follow the album
			for _, r := range c.tracks {
				disc, num, sec, name := parse(r)
				list = append(list, domain.PressingTrack{RecordingID: "b" + r, Disc: disc, Number: num, Name: name, LengthMS: sec * 1000})
			}
			got := []string{}
			for _, it := range matchTracks(items, list).match {
				if it == nil {
					got = append(got, "-")
				} else {
					got = append(got, fmt.Sprintf("%d.%d", *it.Numbers.Disc, *it.Numbers.Track))
				}
			}
			if s := strings.Join(got, "|"); s != c.want {
				t.Fatalf("got %s, want %s", s, c.want)
			}
		})
	}
}

// A file the titles left out stays at the next choice too: the same edition
// again, another one with these recordings, or a choice after a refresh.
func TestFileLeftOutByTitleStaysAtTheNextChoice(t *testing.T) {
	songs := []string{"Dawn", "Quiet Sea", "Rain", "Hill Road at Night", "Last Call"}
	for _, way := range []string{"same edition again", "another with its recordings", "after a refresh"} {
		for _, atOnce := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, delete at once %v", way, atOnce), func(t *testing.T) {
				svc, s, fm, id, root := ownedAlbum(t, songs...)
				if atOnce {
					deleteAtOnce(t, s)
				}
				files := filesUnder(t, root)
				next := relOther
				switch way {
				case "after a refresh":
					for i := range 2 {
						fm.pressings[rgMid][i].Tracks = takeTracks("new", songs...)
					}
				case "another with its recordings":
					next = rgMid + "-other2"
					second := fm.pressings[rgMid][2]
					second.MBID, second.Country = next, "JP"
					fm.pressings[rgMid] = append(fm.pressings[rgMid], second)
				}
				refreshAndScan(t, svc, id)
				if way != "after a refresh" {
					choose(t, svc, s, relOther)
					refreshAndScan(t, svc, id)
				}
				if n := raceString(t, s, "SELECT count(*) FROM items WHERE dropped_at IS NOT NULL"); n != "1" {
					t.Fatalf("%s tracks left out, so the test proves nothing", n)
				}
				choose(t, svc, s, next)
				refreshAndScan(t, svc, id)
				if got := filesUnder(t, root); !slices.Equal(got, files) {
					t.Fatalf("files on disk: %q", got)
				}
			})
		}
	}
}

// A song that is on the new edition twice, in new recordings, keeps its file,
// and another song at a file's number does not take it.
func TestSwitchKeepsFilesByLength(t *testing.T) {
	svc, s, fm, id, root := ownedAlbum(t, "Dawn", "Quiet Sea", "Hill Road", "Overture", "Last Call", "Last Call")
	fm.pressings[rgMid][2].Tracks[1].LengthMS = 90000
	fm.pressings[rgMid][2].Tracks[3].LengthMS = 90000
	for i, id := range []string{"stereo", "mono"} {
		fm.pressings[rgMid][2].Tracks[4+i].ID, fm.pressings[rgMid][2].Tracks[4+i].RecordingID = id, id
	}
	fm.pressings[rgMid][2].Tracks[4].LengthMS = 209000
	deleteAtOnce(t, s)
	refreshAndScan(t, svc, id)
	files := filesUnder(t, root)
	choose(t, svc, s, relOther)
	for range 2 {
		if got := songFiles(t, s); got != "Dawn: 01 - Dawn | Quiet Sea: - | Hill Road: 03 - Hill Road | Overture: - | Last Call: - | Last Call: 04 - Last Call" {
			t.Fatalf("tracks: %s", got)
		}
		refreshAndScan(t, svc, id)
	}
	if got := filesUnder(t, root); !slices.Equal(got, files) || !slices.Contains(got, "Lab Band/Middle (2018)/02 - Rain.mp3") {
		t.Fatalf("files on disk: %q", got)
	}
}
