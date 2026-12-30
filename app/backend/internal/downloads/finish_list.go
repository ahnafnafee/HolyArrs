package downloads

import (
	"errors"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// listWait is how long a finished torrent waits for its file list when the
// Downloader does not give it.
const listWait = 2 * time.Minute

// listWaits says a finished torrent is left for the next sync, because reading
// its file list ended in err. Only the list tells which files were switched
// off before they were complete: on disk they can look whole. After listWait
// the files are taken as they are, so a Downloader that never gives a list
// still gets its downloads imported. A torrent it no longer knows gets no list.
func (m *Manager) listWaits(dr domain.Downloader, id int64, err error) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil || errors.Is(err, ErrNotFound) || dr.Protocol != "torrent" {
		delete(m.noList, id)
		return false
	}
	since, ok := m.noList[id]
	if !ok {
		if m.noList == nil {
			m.noList = map[int64]time.Time{}
		}
		since = m.now()
		m.noList[id] = since
	}
	if m.now().Sub(since) < listWait {
		return true
	}
	delete(m.noList, id)
	return false
}

// onPriority is File.Priority for a client that says only on or off.
func onPriority(on bool) int {
	if on {
		return 1
	}
	return 0
}
