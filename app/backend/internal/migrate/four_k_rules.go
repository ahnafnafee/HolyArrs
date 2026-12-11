package migrate

import (
	"path/filepath"
	"sort"
)

// fourKRules suggests a path rule for one app alone where a 4K app's
// movie folders are not where its root folder leads here but in another
// folder this server sees. Two Radarrs often call their own folders the
// same (/movies), so the 4K app's /movies leads to the other app's
// folder. The 4K app's own recorded file names prove the place: a
// candidate folder is suggested only when it holds them, no other one
// does, and the folder the rules lead to holds none of them.
func fourKRules(p *Plan, candidates []string) []PathRule {
	type group struct{ app, root string }
	votes := map[group]map[string]int{}
	held := map[group]bool{}
	checked := map[group]int{}
	for _, g := range p.Groups {
		for _, it := range g.Items {
			t := it.Title
			if t == nil || t.Kind != "movie" || t.FourK == nil {
				continue
			}
			fk := t.FourK
			// A copy not placed because it shares the main copy's folder is
			// looked for too: that is how two apps with one folder name show.
			if fk.Library == "" || fk.app == "" || fk.oldRoot == "" || fk.Folder == "" {
				continue
			}
			names := recordedNames(fk.File, fk.Qualities)
			if len(names) == 0 {
				continue
			}
			k := group{fk.app, fk.oldRoot}
			// A few files prove the place; past that, or once the place is
			// right or two folders compete, looking further changes nothing.
			if held[k] || len(votes[k]) > 1 || checked[k] >= 20 {
				continue
			}
			checked[k]++
			lib := filepath.FromSlash(fk.Library)
			if recordedFile(lib, fk.Folder, names) != "" {
				held[k] = true
				continue
			}
			for _, c := range candidates {
				cl := filepath.FromSlash(c)
				if sameFolder(cl, lib) || filepath.Clean(cl) == filepath.Clean(lib) {
					continue
				}
				if recordedFile(cl, fk.Folder, names) != "" {
					if votes[k] == nil {
						votes[k] = map[string]int{}
					}
					votes[k][filepath.ToSlash(filepath.Clean(cl))]++
				}
			}
		}
	}
	out := []PathRule{}
	for k, v := range votes {
		// The folder the rules lead to already holds some: it is right.
		if held[k] || len(v) != 1 {
			continue
		}
		for to := range v {
			out = append(out, PathRule{From: k.root, To: to, App: k.app})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].App+out[i].From < out[j].App+out[j].From })
	return out
}
