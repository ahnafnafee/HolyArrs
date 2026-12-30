package mediafiles

import "testing"

// Usenet Releases carry no seeders, so a tie with a torrent goes to Usenet
// however many seeders the torrent lists. Quality, points, a preference and
// Source priority still come first, and the order found never matters.
func TestRankUsenetTie(t *testing.T) {
	usenet := ReleaseFacts{Name: "usenet", Protocol: "usenet", SourcePriority: 25}
	torrent := func(name string, seeders *int, prio int) ReleaseFacts {
		return ReleaseFacts{Name: name, Protocol: "torrent", Seeders: seeders, SourcePriority: prio}
	}
	many, few := torrent("many", ptr(500), 25), torrent("few", ptr(5), 25)
	for _, tc := range []struct {
		name, prefer string
		rels         []ReleaseFacts
		points       map[string]int
		step         map[string]int
		want         []string
	}{
		{"tie", "either", []ReleaseFacts{usenet, few, many}, nil, nil, []string{"usenet", "many", "few"}},
		{"no count listed", "either", []ReleaseFacts{usenet, torrent("none", nil, 25), few}, nil, nil, []string{"usenet", "few", "none"}},
		{"plugin type", "either", []ReleaseFacts{usenet, {Name: "soulseek", Protocol: "soulseek", SourcePriority: 25}, few}, nil, nil, []string{"usenet", "few", "soulseek"}},
		{"better torrent", "either", []ReleaseFacts{usenet, few}, nil, map[string]int{"few": 1}, []string{"few", "usenet"}},
		{"torrent with more points", "either", []ReleaseFacts{usenet, few}, map[string]int{"few": 10}, nil, []string{"few", "usenet"}},
		{"torrents preferred", "torrent", []ReleaseFacts{usenet, few}, nil, nil, []string{"few", "usenet"}},
		{"torrent Source first", "either", []ReleaseFacts{usenet, torrent("first", ptr(5), 10)}, nil, nil, []string{"first", "usenet"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := GoodEveryday()
			b.Protocol.Prefer = tc.prefer
			// Every rotation of the list, and each one reversed.
			for turn := range 2 * len(tc.rels) {
				var rels []ReleaseFacts
				var vs []Verdict
				for k := range tc.rels {
					n := (k + turn) % len(tc.rels)
					if turn >= len(tc.rels) {
						n = len(tc.rels) - 1 - n
					}
					r := tc.rels[n]
					rels = append(rels, r)
					vs = append(vs, Verdict{Passed: true, Step: &StepRef{Index: tc.step[r.Name]}, Points: tc.points[r.Name]})
				}
				Rank(rels, vs, b)
				for i, r := range rels {
					if tc.want[vs[i].Rank-1] != r.Name {
						t.Errorf("turn %d: %s ranked %d, want %v", turn, r.Name, vs[i].Rank, tc.want)
					}
				}
			}
		})
	}
}
