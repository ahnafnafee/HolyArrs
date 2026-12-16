package downloads

import (
	"fmt"
	"path"
	"sort"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// markGroups gives torrents of one Downloader that seed the same data (cross-
// seeds) one Group: the same content path, or, where the client listed their
// files, the same files by relative name and size. Names or sizes alone never
// join two torrents; Usenet rows never get a Group.
func markGroups(rows []*DownloadRow, job func(downloaderID int64, hash string) (Job, bool)) {
	parent := make([]int, len(rows))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	first := map[string]int{}
	join := func(key string, i int) {
		if j, ok := first[key]; ok {
			parent[find(i)] = find(j)
			return
		}
		first[key] = i
	}
	for i, r := range rows {
		if r.Protocol != "torrent" || r.Hash == "" {
			continue
		}
		j, ok := job(r.DownloaderID, r.Hash)
		if !ok {
			continue
		}
		if p := domain.PathKey(contentOf(j)); p != "" {
			join(fmt.Sprintf("%d|p|%s", r.DownloaderID, p), i)
		}
		if sig := filesSig(j); sig != "" {
			join(fmt.Sprintf("%d|f|%d|%s", r.DownloaderID, j.Size, sig), i)
		}
	}
	members := map[int][]int{}
	for i := range rows {
		root := find(i)
		members[root] = append(members[root], i)
	}
	for _, m := range members {
		if len(m) < 2 {
			continue
		}
		ids := make([]string, 0, len(m))
		for _, i := range m {
			ids = append(ids, rows[i].Hash)
		}
		sort.Strings(ids)
		g := fmt.Sprintf("%d:%s", rows[m[0]].DownloaderID, ids[0])
		for _, i := range m {
			rows[i].Group = g
		}
	}
}

// filesSig is a torrent's listed files by relative name and size, leaving
// out the extras cross-seeds often differ in (.nfo, .txt, .srt, samples);
// "" when the client did not list them.
func filesSig(j Job) string {
	var parts []string
	for _, f := range j.Files {
		name := strings.ToLower(strings.ReplaceAll(f.Name, `\`, "/"))
		if i := strings.Index(name, "/"); i >= 0 {
			name = name[i+1:] // the top folder is the torrent's own name
		}
		switch path.Ext(name) {
		case ".nfo", ".txt", ".srt":
			continue
		}
		if strings.Contains(path.Base(name), "sample") {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%d", name, f.Size))
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}
