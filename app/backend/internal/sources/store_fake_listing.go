package sources

import (
	"context"
	"encoding/json"
)

// keptHash is what earlier searches kept about an info hash: the names it was
// listed under, and whether it was refused as a fake listing.
type keptHash struct {
	names []string
	fake  bool
}

func (s *Searcher) hashesKept(ctx context.Context, hashes map[string][]int) map[string]keptHash {
	out := map[string]keptHash{}
	want := make([]string, 0, len(hashes))
	for h := range hashes {
		want = append(want, h)
	}
	list, err := json.Marshal(want)
	if err != nil || len(want) == 0 {
		return out
	}
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT info_hash, name, instr(COALESCE(verdict, ''), '"rule":"`+fakeRule+`"') > 0
		FROM releases WHERE info_hash IN (SELECT value FROM json_each(?))`, string(list))
	if err != nil {
		return out // this search's own names still count
	}
	defer rows.Close()
	for rows.Next() {
		var h, name string
		var fake bool
		if rows.Scan(&h, &name, &fake) != nil {
			continue
		}
		k := out[h]
		k.names, k.fake = append(k.names, name), k.fake || fake
		out[h] = k
	}
	return out
}
