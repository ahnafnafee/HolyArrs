package library

import (
	"fmt"
	"strings"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Each row and track is "recordings disc.number title": the same letter and
// title is the same recording. A row ends in "kept" when only its file keeps
// it. want is the title of the row behind
// each track, "-" for none; a row's title gets "#disc.number" when another row
// has it too.
func TestMatchTracks(t *testing.T) {
	parse := func(s string) (rec string, disc, num int, name, state string) {
		if _, err := fmt.Sscanf(s, "%s %d.%d", &rec, &disc, &num); err != nil {
			t.Fatal(s, err)
		}
		name = strings.SplitN(s, " ", 3)[2]
		if n, ok := strings.CutSuffix(name, " kept"); ok {
			name, state = n, "kept"
		}
		return rec + name, disc, num, name, state
	}
	usual := []string{"a 1.1 Dawn", "a 1.2 Rain", "a 1.3 Hill Road", "a 1.4 Last Call"}
	for _, c := range []struct {
		name         string
		rows, tracks []string
		want         string
	}{
		{"moved numbers", usual, []string{"b 1.1 Dawn", "b 1.2 Quiet Sea", "b 1.3 Rain", "b 1.4 Hill Road", "b 1.5 Last Call"}, "Dawn|-|Rain|Hill Road|Last Call"},
		{"another order", usual, []string{"b 1.1 Last Call", "b 1.2 Hill Road", "b 1.3 Rain", "b 1.4 Dawn"}, "Last Call|Hill Road|Rain|Dawn"},
		{"one disc becomes two", usual, []string{"b 1.1 Dawn", "b 1.2 Rain", "b 2.1 Hill Road", "b 2.2 Last Call"}, "Dawn|Rain|Hill Road|Last Call"},
		{"a song less", usual, []string{"b 1.1 Dawn", "b 1.2 Hill Road", "b 1.3 Last Call"}, "Dawn|Hill Road|Last Call"},
		{"moved numbers, one title longer", usual,
			[]string{"b 1.1 Dawn", "b 1.2 Quiet Sea", "b 1.3 Rain", "b 1.4 Hill Road at Night", "b 1.5 Last Call"}, "Dawn|-|Rain|-|Last Call"},
		{"two swapped, one title longer", usual, []string{"b 1.1 Rain", "b 1.2 Dawn (Album Edit)", "b 1.3 Hill Road", "b 1.4 Last Call"}, "Rain|-|Hill Road|Last Call"},
		{"titles used twice move in order", []string{"a 1.1 Intro", "a 1.2 Rain", "a 1.3 Intro"},
			[]string{"b 1.1 Quiet Sea", "b 1.2 Intro", "b 1.3 Rain", "b 1.4 Intro"}, "-|Intro#1.1|Rain|Intro#1.3"},
		{"titles used twice stay on their disc", []string{"a 1.1 Dawn", "a 1.2 Rain", "a 2.1 Dawn", "a 2.2 Rain"},
			[]string{"b 1.1 Dawn", "b 1.2 Rain", "b 2.1 Dawn", "b 2.2 Rain"}, "Dawn#1.1|Rain#1.2|Dawn#2.1|Rain#2.2"},
		{"one of two equal titles goes", []string{"a 1.1 Dawn", "a 1.2 Dawn", "a 1.3 Rain"}, []string{"b 1.1 Dawn", "b 1.2 Rain"}, "Dawn#1.1|Rain"},
		{"one of two equal titles goes: the first stays", []string{"a 1.1 Intro", "a 1.2 Rain", "a 1.3 Intro"},
			[]string{"b 1.1 Quiet Sea", "b 1.2 Intro"}, "-|Intro#1.1"},
		{"an equal title stays at its number", []string{"a 1.1 Dawn", "a 1.2 Outro", "a 1.3 Rain", "a 1.4 Outro"},
			[]string{"b 1.1 Outro", "b 1.2 Outro", "b 1.3 Dawn", "b 1.4 Rain"}, "Outro#1.4|Outro#1.2|Dawn|Rain"},
		{"kept song comes back as a remaster", []string{"a 1.1 Dawn", "a 1.4 Last Call kept", "b 1.4 Hidden Tune"},
			[]string{"c 1.1 Dawn", "c 1.4 Last Call (2011 Remaster)"}, "Dawn|Last Call"},
		{"kept song's number under other titles", []string{"a 1.1 Dawn", "a 1.4 Last Call kept", "b 1.4 Hidden Tune"},
			[]string{"c 1.1 Morgenrot", "c 1.4 Letzte Runde"}, "Dawn|Last Call"},
		{"one recording on two discs", []string{"a 1.1 Dawn", "a 2.1 Dawn"}, []string{"a 1.1 Dawn", "a 2.1 Dawn"}, "Dawn#1.1|Dawn#2.1"},
		{"live edition goes by number", usual, []string{"b 1.1 Dawn (Live)", "b 1.2 Rain (Live)", "b 1.3 Hill Road (Live)", "b 1.4 Last Call (Live)"}, "Dawn|Rain|Hill Road|Last Call"},
		{"translated edition goes by number", usual, []string{"b 1.1 Morgenrot", "b 1.2 Regen", "b 1.3 Weg am Berg", "b 1.4 Letzte Runde"}, "Dawn|Rain|Hill Road|Last Call"},
		{"another song at the number", usual, []string{"a 1.1 Dawn", "a 1.2 Rain", "a 1.3 Hill Road", "b 1.4 Hidden Tune"}, "Dawn|Rain|Hill Road|Last Call"},
	} {
		t.Run(c.name, func(t *testing.T) {
			items, names := []mediafiles.Item{}, map[string]int{}
			for _, r := range c.rows {
				rec, disc, num, name, state := parse(r)
				items = append(items, matchRow(len(items)+1, rec, name, disc, num, state == "kept"))
				names[name]++
			}
			list := []domain.PressingTrack{}
			for _, r := range c.tracks {
				rec, disc, num, name, _ := parse(r)
				list = append(list, domain.PressingTrack{RecordingID: rec, Disc: disc, Number: num, Name: name})
			}
			got := []string{}
			for _, it := range matchTracks(items, list).match {
				s := "-"
				if it != nil {
					if s = *it.Name; names[s] > 1 && strings.Contains(c.want, "#") {
						s += fmt.Sprintf("#%d.%d", *it.Numbers.Disc, *it.Numbers.Track)
					}
				}
				got = append(got, s)
			}
			if s := strings.Join(got, "|"); s != c.want {
				t.Fatalf("got %s, want %s", s, c.want)
			}
		})
	}
}

func matchRow(id int, rec, name string, disc, num int, kept bool) mediafiles.Item {
	it := mediafiles.Item{Numbers: mediafiles.Numbers{Disc: &disc, Track: &num}, RecordingID: &rec, Name: &name, SourceIDs: map[string]string{"musicbrainz": "track " + rec}}
	it.ID = int64(id)
	if kept {
		now := time.Now()
		it.DroppedAt = &now
	}
	return it
}

// matchOldWay is the matching before titles counted: ids, then the number.
func matchOldWay(items []mediafiles.Item, tracks []domain.PressingTrack) []*mediafiles.Item {
	match, claimed := make([]*mediafiles.Item, len(tracks)), map[int]bool{}
	for _, ok := range []func(it mediafiles.Item, tr domain.PressingTrack) bool{
		func(it mediafiles.Item, tr domain.PressingTrack) bool {
			return it.SourceIDs["musicbrainz"] == tr.ID
		},
		func(it mediafiles.Item, tr domain.PressingTrack) bool { return *it.RecordingID == tr.RecordingID },
		func(it mediafiles.Item, tr domain.PressingTrack) bool {
			return *it.Numbers.Disc == tr.Disc && *it.Numbers.Track == tr.Number
		},
	} {
		for i, tr := range tracks {
			for j := range items {
				if match[i] == nil && !claimed[j] && ok(items[j], tr) {
					match[i], claimed[j] = &items[j], true
				}
			}
		}
	}
	return match
}
