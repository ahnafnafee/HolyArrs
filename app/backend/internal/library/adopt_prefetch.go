package library

import (
	"context"
	"path"
	"strconv"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// prefetcher is a metadata source that fetches many lookups in few requests
// (the metadata server's batch route) and answers them later from memory.
type prefetcher interface {
	Prefetch(ctx context.Context, reads []metadata.TMDBRead) int
}

// scanWindow is how many folders' lookups one batch carries.
const scanWindow = 40

// tagRead is the first lookup movieByTag makes for tags.
func tagRead(tags []string) (metadata.TMDBRead, bool) {
	if len(tags) == 0 {
		return metadata.TMDBRead{}, false
	}
	source, id, _ := strings.Cut(tags[0], ":")
	if source == "imdb" {
		return metadata.IMDbFindRead(id), true
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return metadata.MovieDetailRead(n), err == nil && n > 0
}

// folderRead is the first lookup matchFolder makes for a folder.
func folderRead(folder string) metadata.TMDBRead {
	folder = matchingLookup(folder)
	if r, ok := tagRead(idTags(folder, false)); ok {
		return r
	}
	name, year := FolderName(strings.TrimSpace(reTMDBTag.ReplaceAllString(folder, "")))
	return metadata.MovieSearchRead(name, year)
}

// movieRead is the first lookup matchMovieFolder makes for the folder rel.
func movieRead(root, rel string) metadata.TMDBRead {
	if reTMDBTag.MatchString(path.Base(rel)) {
		return folderRead(rel)
	}
	v, _ := mainCandidateVideo(root, rel, nil, false)
	if r, ok := tagRead(fileTags(rel, v.Path)); ok {
		return r
	}
	return folderRead(rel)
}

// scanAhead fetches the lookups of a scan's folders one window ahead of
// the scan, so each folder's lookup is answered from memory.
type scanAhead struct {
	index map[string]int // full relative paths: basenames can repeat across groups
	ready []chan struct{}
	free  chan struct{}
	stop  chan struct{}
	at    int
}

// close stops fetching ahead (the scan ended).
func (a *scanAhead) close() {
	if a != nil {
		close(a.stop)
	}
}

// startAhead starts fetching folders' lookups; nil when md cannot batch. With
// the Library folder's root, the id tag on a folder's File counts too.
func startAhead(ctx context.Context, md metadata.Provider, folders []string, root ...string) *scanAhead {
	p, ok := md.(prefetcher)
	if !ok || len(folders) == 0 {
		return nil
	}
	windows := (len(folders) + scanWindow - 1) / scanWindow
	a := &scanAhead{index: map[string]int{}, free: make(chan struct{}, windows+1), stop: make(chan struct{}), at: -1}
	for i, f := range folders {
		// Two folders can share a name; the first one is reached first.
		if _, dup := a.index[f]; !dup {
			a.index[f] = i
		}
	}
	for range windows {
		a.ready = append(a.ready, make(chan struct{}))
	}
	a.free <- struct{}{}
	go func() {
		for w := range a.ready {
			select {
			case <-a.free:
			case <-a.stop:
			case <-ctx.Done():
			}
			if ctx.Err() == nil && !a.stopped() {
				end := min(len(folders), (w+1)*scanWindow)
				reads := make([]metadata.TMDBRead, 0, end-w*scanWindow)
				for _, f := range folders[w*scanWindow : end] {
					if len(root) > 0 {
						reads = append(reads, movieRead(root[0], f))
					} else {
						reads = append(reads, folderRead(f))
					}
				}
				p.Prefetch(ctx, reads)
			}
			close(a.ready[w])
		}
	}()
	return a
}

func (a *scanAhead) stopped() bool {
	select {
	case <-a.stop:
		return true
	default:
		return false
	}
}

// wait waits until folder's lookup was fetched (or tried); a folder not in
// the scan's list does not wait.
func (a *scanAhead) wait(ctx context.Context, folder string) {
	if a == nil {
		return
	}
	i, ok := a.index[folder]
	if !ok {
		return
	}
	w := i / scanWindow
	// Entering a window lets the next one be fetched meanwhile; a jump over
	// several windows frees one fetch per window crossed.
	for ; a.at < w; a.at++ {
		select {
		case a.free <- struct{}{}:
		default:
		}
	}
	select {
	case <-a.ready[w]:
	case <-ctx.Done():
	}
}

// scanLookups lists the relative folder paths a scan will look up, in scan order: those
// it reads (at most limit), less those already in the Library. names are paths
// inside the Library folder; a lookup goes by the last part.
func scanLookups(names []string, limit int, known map[string]int64, fold bool) []string {
	var out []string
	for i, n := range names {
		if i >= limit {
			break
		}
		if _, ok := known[FolderKey(n, fold)]; !ok {
			out = append(out, n)
		}
	}
	return out
}
