package downloads

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// replaceableCategory reports whether a torrent in category may be moved to
// dr.CategoryAfterReplace: either one of dr's own categories or a ".cross"
// variant of one (e.g. "radarr.cross", "tv.cross").
func replaceableCategory(dr domain.Downloader, category string) bool {
	if ownCategory(dr.Categories(), category) {
		return true
	}
	low := strings.ToLower(strings.TrimSpace(category))
	if !strings.HasSuffix(low, ".cross") {
		return false
	}
	base := category[:len(category)-len(".cross")]
	return ownCategory(dr.Categories(), base)
}

// moveExtraReplaced lists dr's torrents once and moves any cross-seeds of
// ready primary downloads and any torrents seeding an adopted/migrated
// replaced file that do not still serve another present Library file.
func (m *Manager) moveExtraReplaced(ctx context.Context, dr domain.Downloader, files []ReplacedFile, primaryReady, primaryBlocked, alreadyHandled map[string]bool) {
	cat := dr.CategoryAfterReplace
	var moved []Job
	var failed []struct {
		job Job
		err error
	}

	_ = m.ControlEngine(ctx, dr, func(e Engine) error {
		mv, ok := e.(Mover)
		if !ok {
			return ErrNotSupported
		}
		jobs, err := e.List(ctx, "")
		if err != nil || len(jobs) == 0 {
			return err
		}
		byHash := make(map[string]Job, len(jobs))
		for _, j := range jobs {
			byHash[strings.ToLower(j.ID)] = j
		}

		// Collect content paths and sizes of blocked and ready primary downloads.
		blockedPaths := map[string]bool{}
		blockedSizes := map[int64][]Job{}
		for h := range primaryBlocked {
			if pj, ok := byHash[h]; ok {
				if p := domain.PathKey(contentOf(pj)); p != "" {
					blockedPaths[p] = true
				}
				if pj.Size > 0 {
					blockedSizes[pj.Size] = append(blockedSizes[pj.Size], pj)
				}
			}
		}
		readyPaths := map[string]bool{}
		readySizes := map[int64][]Job{}
		for h := range primaryReady {
			if pj, ok := byHash[h]; ok {
				if p := domain.PathKey(contentOf(pj)); p != "" {
					readyPaths[p] = true
				}
				if pj.Size > 0 {
					readySizes[pj.Size] = append(readySizes[pj.Size], pj)
				}
			}
		}

		// Cache e.Get results so each candidate torrent is fetched at most once.
		gotFiles := map[string]Job{}
		loadFiles := func(j Job) Job {
			if len(j.Files) > 0 {
				return j
			}
			h := strings.ToLower(j.ID)
			if cached, ok := gotFiles[h]; ok {
				return cached
			}
			if full, err := e.Get(ctx, j.ID); err == nil && len(full.Files) > 0 {
				gotFiles[h] = full
				return full
			}
			gotFiles[h] = j
			return j
		}

		// Cache remaining present files per (titleID, root) for adopted multi-file packs.
		skipRels := make(map[string]bool, len(files))
		for _, f := range files {
			skipRels[filepath.ToSlash(filepath.Clean(f.Rel))] = true
		}
		type titleRoot struct {
			titleID int64
			root    string
		}
		presentCache := map[titleRoot][]mediafiles.TitleFileRef{}
		remainingPresent := func(f ReplacedFile) []mediafiles.TitleFileRef {
			if f.TitleID == 0 || f.Root == "" {
				return nil
			}
			k := titleRoot{f.TitleID, f.Root}
			if cached, ok := presentCache[k]; ok {
				return cached
			}
			all, err := mediafiles.PresentTitleFiles(ctx, m.Store.Read(), f.TitleID, f.Root)
			if err != nil {
				presentCache[k] = nil
				return nil
			}
			var rest []mediafiles.TitleFileRef
			for _, ref := range all {
				if !skipRels[filepath.ToSlash(filepath.Clean(ref.RelativePath))] {
					rest = append(rest, ref)
				}
			}
			presentCache[k] = rest
			return rest
		}

		for _, j := range jobs {
			h := strings.ToLower(j.ID)
			if alreadyHandled[h] || primaryBlocked[h] {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(j.Category), strings.TrimSpace(cat)) {
				continue
			}
			if !replaceableCategory(dr, j.Category) {
				continue
			}

			// If this torrent is a cross-seed of a blocked primary download, skip it.
			pk := domain.PathKey(contentOf(j))
			if pk != "" && blockedPaths[pk] {
				continue
			}
			if bjs := blockedSizes[j.Size]; len(bjs) > 0 && sameCrossSeedFiles(loadFiles, j, bjs) {
				continue
			}

			// 1. Cross-seed of an eligible primary download.
			matchedByPrimary := (pk != "" && readyPaths[pk])
			if !matchedByPrimary {
				if rjs := readySizes[j.Size]; len(rjs) > 0 && sameCrossSeedFiles(loadFiles, j, rjs) {
					matchedByPrimary = true
				}
			}

			// 2. Direct file match (inode on shared disk, or exact size + path/title)
			//    for adopted, migrated, or renamed files.
			var matchedFile *ReplacedFile
			if !matchedByPrimary {
				for i := range files {
					if matchesReplacedFile(dr, j, files[i], loadFiles) {
						matchedFile = &files[i]
						break
					}
				}
			}

			if !matchedByPrimary && matchedFile == nil {
				continue
			}

			// For torrents not tied to an already-verified primary download, check
			// whether a multi-file pack still serves another present Library file.
			if !matchedByPrimary && matchedFile != nil {
				full := loadFiles(j)
				if packStillServes(dr, full, *matchedFile, remainingPresent(*matchedFile)) {
					continue
				}
			}

			if err := mv.SetCategory(ctx, j.ID, cat); err != nil {
				failed = append(failed, struct {
					job Job
					err error
				}{j, err})
			} else {
				moved = append(moved, j)
			}
		}
		return nil
	})

	for _, j := range moved {
		summary := fmt.Sprintf("Moved %s to %s after its file was replaced", j.Name, cat)
		if j.Name == "" {
			summary = "Moved to " + cat + " after its file was replaced"
		}
		m.extraReplacedEvent(ctx, dr.ID, j.ID, cat, "download_changed", summary)
	}
	for _, f := range failed {
		m.extraReplacedEvent(ctx, dr.ID, f.job.ID, cat, "download_not_moved",
			fmt.Sprintf("Could not move the replaced torrent %s to %s in %s: %v", f.job.Name, cat, dr.Name, firstLine(f.err.Error())))
	}
}

func (m *Manager) extraReplacedEvent(ctx context.Context, downloaderID int64, hash, cat, kind, summary string) {
	e := &domain.Event{
		Actor:   domain.System,
		Kind:    kind,
		Summary: summary,
		Data:    map[string]any{"downloader_id": downloaderID, "hash": hash, "category": cat},
	}
	if m.Store.AddEvent(ctx, e) == nil && m.Live != nil {
		m.Live.Publish("event", e)
	}
}

func sameCrossSeedFiles(loadFiles func(Job) Job, cand Job, peers []Job) bool {
	cf := loadFiles(cand)
	csig := filesSig(cf)
	if csig == "" {
		return false
	}
	for _, p := range peers {
		if ps := filesSig(loadFiles(p)); ps != "" && ps == csig {
			return true
		}
	}
	return false
}

// matchesReplacedFile reports whether torrent j seeds replaced file f.
// It uses cheap pre-filters on j before touching disk or calling e.Get.
func matchesReplacedFile(dr domain.Downloader, j Job, f ReplacedFile, loadFiles func(Job) Job) bool {
	oldSize := f.Size
	if oldSize <= 0 {
		return false
	}
	// Quick pre-filter: a torrent smaller than the file cannot hold it.
	if j.Size > 0 && j.Size < oldSize {
		return false
	}
	exactSize := j.Size == oldSize
	nearSize := j.Size >= oldSize && j.Size <= oldSize+(50<<20)
	nameRelevant := torrentNameMatchesFile(j.Name, f.Rel)

	// Narrow candidates before doing any disk stat or e.Get RPC.
	if !exactSize && !nearSize && !nameRelevant {
		return false
	}

	mapped, ok := mapTorrentPath(contentOf(j), dr.PathMap)
	if ok && f.Info != nil {
		if fi, isDir := statMapped(mapped); fi != nil {
			if !isDir {
				return os.SameFile(f.Info, fi)
			}
			// Multi-file directory on local disk: inspect files of matching size.
			full := loadFiles(j)
			saveMapped, saveOK := mapTorrentPath(j.SavePath, dr.PathMap)
			for _, jf := range full.Files {
				if jf.Size != oldSize {
					continue
				}
				if tfi := statTorrentEntry(mapped, saveMapped, saveOK, jf.Name); tfi != nil && os.SameFile(f.Info, tfi) {
					return true
				}
			}
			// If client did not list files, check direct children of mapped folder.
			if len(full.Files) == 0 && matchDirSameFile(mapped, f.Info) {
				return true
			}
			// On a local disk where the torrent's files exist, inode mismatch is authoritative.
			return false
		}
	}

	// Remote / non-local fallback: match by exact byte size + path/title relevance.
	if exactSize && (nameRelevant || strings.EqualFold(path.Base(strings.ReplaceAll(contentOf(j), `\`, "/")), filepath.Base(f.Rel))) {
		return true
	}
	full := loadFiles(j)
	if len(full.Files) == 0 {
		return false
	}
	oldBase := strings.ToLower(filepath.Base(f.Rel))
	for _, jf := range full.Files {
		if jf.Size != oldSize {
			continue
		}
		jBase := strings.ToLower(path.Base(strings.ReplaceAll(jf.Name, `\`, "/")))
		if jBase == oldBase {
			return true
		}
		// Renamed Library file with remote qBittorrent: require exact byte size
		// on a substantial media file (>= 10 MiB) plus title token match.
		if oldSize >= 10<<20 && nameRelevant && isMediaExt(jBase) {
			return true
		}
	}
	return false
}

// packStillServes reports whether a multi-file torrent still supplies any
// remaining present Library file for the same Title.
func packStillServes(dr domain.Downloader, j Job, f ReplacedFile, remaining []mediafiles.TitleFileRef) bool {
	if len(remaining) == 0 {
		return false
	}
	mediaFiles := torrentMediaFiles(j)
	if len(mediaFiles) <= 1 {
		return false
	}
	// Pre-index remaining present files by size and stat their local FileInfo once.
	type remInfo struct {
		ref  mediafiles.TitleFileRef
		base string
		fi   os.FileInfo
	}
	bySize := map[int64][]remInfo{}
	for _, r := range remaining {
		ri := remInfo{
			ref:  r,
			base: strings.ToLower(filepath.Base(r.RelativePath)),
			fi:   statInRootSafe(f.Root, r.RelativePath),
		}
		sz := r.SizeBytes
		if sz == 0 && ri.fi != nil {
			sz = ri.fi.Size()
		}
		if sz > 0 {
			bySize[sz] = append(bySize[sz], ri)
		}
	}
	if len(bySize) == 0 {
		return false
	}
	mapped, mappedOK := mapTorrentPath(contentOf(j), dr.PathMap)
	saveMapped, saveOK := mapTorrentPath(j.SavePath, dr.PathMap)
	for _, jf := range mediaFiles {
		cands := bySize[jf.Size]
		if len(cands) == 0 {
			continue
		}
		jBase := strings.ToLower(path.Base(strings.ReplaceAll(jf.Name, `\`, "/")))
		var tfi os.FileInfo
		if mappedOK {
			tfi = statTorrentEntry(mapped, saveMapped, saveOK, jf.Name)
		}
		for _, c := range cands {
			if tfi != nil && c.fi != nil && os.SameFile(tfi, c.fi) {
				return true
			}
			if tfi == nil && (c.base == jBase || jf.Size >= 10<<20) {
				return true
			}
		}
	}
	return false
}

// torrentMediaFiles are a torrent's videos and tracks. A sample clip counts
// too: only a file the Library holds keeps the torrent.
func torrentMediaFiles(j Job) []File {
	var out []File
	for _, f := range j.Files {
		base := strings.ToLower(path.Base(strings.ReplaceAll(f.Name, `\`, "/")))
		if !isMediaExt(base) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// sampleClip says a torrent's file, by its lower-case base name, is a sample
// clip and not a video that only has the word in its title.
func sampleClip(base string, size int64) bool {
	return size < mediafiles.SampleBelow && strings.Contains(base, "sample")
}

func isMediaExt(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".mkv", ".mp4", ".avi", ".m4v", ".mov", ".ts", ".m2ts", ".wmv", ".webm",
		".flac", ".mp3", ".m4a", ".ogg", ".opus", ".wav", ".alac", ".aac", ".wma", ".aiff":
		return true
	}
	return false
}

func mapTorrentPath(p string, maps []domain.PathMap) (string, bool) {
	if strings.TrimSpace(p) == "" {
		return "", false
	}
	return domain.MapPath(p, maps)
}

func statMapped(abs string) (os.FileInfo, bool) {
	clean := filepath.Clean(abs)
	dir, base := filepath.Dir(clean), filepath.Base(clean)
	if dir == "" || base == "" || !filepath.IsLocal(base) {
		return nil, false
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, false
	}
	defer r.Close()
	fi, err := r.Stat(base)
	if err != nil {
		return nil, false
	}
	return fi, fi.IsDir()
}

func statInRootSafe(root, rel string) os.FileInfo {
	if root == "" || rel == "" {
		return nil
	}
	clean := filepath.FromSlash(rel)
	if !filepath.IsLocal(clean) {
		return nil
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer r.Close()
	fi, err := r.Stat(clean)
	if err != nil {
		return nil
	}
	return fi
}

func statTorrentEntry(mappedContent, mappedSave string, saveOK bool, entryName string) os.FileInfo {
	rel := strings.TrimPrefix(strings.ReplaceAll(entryName, `\`, "/"), "/")
	if saveOK && mappedSave != "" {
		if fi := statInRootSafe(mappedSave, rel); fi != nil {
			return fi
		}
	}
	// Strip leading top-level folder if mappedContent already points to that folder.
	if i := strings.Index(rel, "/"); i >= 0 {
		if fi := statInRootSafe(mappedContent, rel[i+1:]); fi != nil {
			return fi
		}
	}
	return statInRootSafe(mappedContent, rel)
}

func matchDirSameFile(dir string, target os.FileInfo) bool {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer r.Close()
	d, err := r.Open(".")
	if err != nil {
		return false
	}
	defer d.Close()
	entries, err := d.ReadDir(-1)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() || !filepath.IsLocal(e.Name()) {
			continue
		}
		if fi, err := r.Stat(e.Name()); err == nil && os.SameFile(target, fi) {
			return true
		}
	}
	return false
}

// torrentNameMatchesFile reports whether torrentName shares at least one
// meaningful word (length >= 3, not a stopword, codec or bare number such as a year) with rel's folder
// or filename.
func torrentNameMatchesFile(torrentName, rel string) bool {
	if torrentName == "" || rel == "" {
		return false
	}
	tWords := meaningfulTokens(torrentName)
	if len(tWords) == 0 {
		return false
	}
	for tok := range meaningfulTokens(rel) {
		if tWords[tok] {
			return true
		}
	}
	return false
}

func meaningfulTokens(s string) map[string]bool {
	out := map[string]bool{}
	var cur strings.Builder
	flush := func() {
		if w := cur.String(); len(w) >= 3 && strings.Trim(w, "0123456789") != "" {
			switch w {
			case "the", "and", "for", "mkv", "mp4", "avi", "flac", "mp3", "season", "episode", "1080p", "2160p", "720p", "web", "bluray", "remux", "h264", "h265", "x264", "x265":
			default:
				out[w] = true
			}
		}
		cur.Reset()
	}
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}
