package sources_test

import (
	"github.com/HolyArrs/holyarrs/app/backend/internal/downloads"
	"github.com/HolyArrs/holyarrs/app/backend/internal/sources"
)

func init() {
	sources.SetNoDownloadWaited(downloads.NoDownloadWaitedSQL)
	sources.SetWithDownloads(func(sr *sources.Searcher) *sources.Searcher {
		m := &downloads.Manager{Store: sr.Store}
		sr.LiveTorrents, sr.DownloadLive = m.LiveTorrents, m.IsLive
		return sr
	})
}
