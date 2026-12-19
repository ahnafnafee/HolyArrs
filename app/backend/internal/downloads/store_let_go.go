package downloads

// DownloaderRemovedReason is the reason a failed or removed-outside download
// is closed with when its Downloader is removed.
const DownloaderRemovedReason = "the Downloader was removed"

// NoDownloadWaitedSQL is true when the Slot's Download column col names no
// Download, or one it no longer waits on: it failed, was removed outside
// HolyArrs, or was closed with its Downloader. A Download a person removed
// (Block it only) or moved out still counts: they pick the next Release.
func NoDownloadWaitedSQL(col string) string {
	return `(` + col + ` IS NULL OR EXISTS (SELECT 1 FROM downloads lg WHERE lg.id = ` + col + `
		AND (lg.state IN ('failed', 'vanished') OR lg.state = 'cleaned' AND lg.state_reason = '` + DownloaderRemovedReason + `')))`
}
