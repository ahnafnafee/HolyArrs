package sources

import (
	"context"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// An old app numbers a show the way release names do, so an imported
// blocklist entry lands on the episodes in that numbering: the alt numbers of
// a chosen episode order first, and the TMDB ones stored beside them for a
// number no episode is named by, as a search reads them.
func TestImportTurnedDownUsesNamedNumbers(t *testing.T) {
	for _, c := range []struct {
		name  string
		exact []EpisodeNumber
		want  []string
	}{
		{"Copper.Valley.S01E03.1080p.WEB-GRP", []EpisodeNumber{{Season: 1, Episode: 3}}, []string{"S01E02"}},
		{"Copper.Valley.S01E03.1080p.WEB-GRP", nil, []string{"S01E02"}},
		{"Copper.Valley.S07.1080p.WEB-GRP", []EpisodeNumber{{Season: 7, Episode: 1}, {Season: 7, Episode: 2}}, []string{"S02E01", "S02E02"}},
		{"Copper.Valley.S02E01.1080p.WEB-GRP", []EpisodeNumber{{Season: 2, Episode: 1}}, []string{"S02E01"}},
		{"Copper.Valley.S02E01.1080p.WEB-GRP", nil, []string{"S02E01"}},
		{"Copper.Valley.S09E01.1080p.WEB-GRP", []EpisodeNumber{{Season: 9, Episode: 1}}, nil},
		// Episode 0 is one episode, never the whole season.
		{"Copper.Valley.S01E00.1080p.WEB-GRP", []EpisodeNumber{{Season: 1, Episode: 0}}, nil},
		{"Copper.Valley.S01E00.1080p.WEB-GRP", nil, nil},
		{"Copper.Valley.S07.1080p.WEB-GRP", nil, []string{"S02E01", "S02E02"}},
	} {
		t.Run(c.name+" "+strings.Join(c.want, ","), func(t *testing.T) {
			f := seedShow(t, "http://127.0.0.1:1/api", nil)
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1, '$.alt_episode', 3) WHERE id = ?`, f.items["S01E02"])
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 1, '$.alt_episode', 2) WHERE id = ?`, f.items["S01E03"])
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 7, '$.alt_episode', 1) WHERE id = ?`, f.items["S02E01"])
			exec(t, f.fixture, `UPDATE items SET numbers = json_set(numbers, '$.alt_season', 7, '$.alt_episode', 2) WHERE id = ?`, f.items["S02E02"])
			id, made, err := ImportTurnedDown(context.Background(), f.s, TurnDownIn{TitleID: f.titleID, Name: c.name, Protocol: "torrent", Reason: "old", Episodes: c.exact}, domain.System)
			if len(c.want) == 0 {
				if err != ErrNoSlotMatches {
					t.Fatalf("an episode nothing numbers this way matched: %v", err)
				}
				return
			}
			if err != nil || !made {
				t.Fatalf("made %v: %v", made, err)
			}
			var got string
			if err := f.s.Read().QueryRow("SELECT matched_slot_ids FROM releases WHERE id = ?", id).Scan(&got); err != nil {
				t.Fatal(err)
			}
			var want []int64
			for _, l := range c.want {
				want = append(want, f.slots[l])
			}
			slices.Sort(want)
			var ids []string
			for _, n := range want {
				ids = append(ids, itoa(n))
			}
			if exp := "[" + strings.Join(ids, ",") + "]"; got != exp {
				t.Errorf("turned down for slots %s, want %s (%v)", got, exp, c.want)
			}
		})
	}
}
