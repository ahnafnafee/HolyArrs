package shows

import (
	"path"
	"strings"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// adoptFileInfo is the media info of one mapped file: the quality step its
// name gives, and with read its header facts. It reads the disk, so it runs
// before the write.
func adoptFileInfo(root string, af library.AdoptEpisodeFile, read bool, original string) map[string]any {
	release := strings.TrimSuffix(path.Base(af.Path), path.Ext(af.Path))
	p := releasename.Parse(release, releasename.Hints{Size: af.Size, Show: true})
	info := map[string]any{"step": mediafiles.StepFor(p)}
	if read {
		if inspected, ok := library.InspectLibraryVideo(root, af.Path, info, false, original); ok {
			info = inspected
		}
	}
	return info
}

// inspectAdoptFiles reads the header facts of every mapped file with
// episodes, outside the write. A few files are read at once: on a network
// folder each read mostly waits on the network.
func inspectAdoptFiles(root string, files []library.AdoptEpisodeFile, original string) map[string]map[string]any {
	infos := make([]map[string]any, len(files))
	sem := make(chan struct{}, inspectAtOnce)
	var wg sync.WaitGroup
	for i, af := range files {
		if len(af.Keys) == 0 {
			continue
		}
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			// A panic here is outside the job's recover and would stop the
			// app; a file the reader chokes on keeps what its name gives.
			defer func() {
				if recover() != nil {
					infos[i] = adoptFileInfo(root, af, false, original)
				}
			}()
			infos[i] = adoptFileInfo(root, af, true, original)
		})
	}
	wg.Wait()
	out := make(map[string]map[string]any, len(files))
	for i, af := range files {
		if infos[i] != nil {
			out[af.Path] = infos[i]
		}
	}
	return out
}

// inspectAtOnce is how many files inspectAdoptFiles reads at once. More
// gave no gain on a WebDAV mount and made it slow its answers.
const inspectAtOnce = 4
