package jobs

// Job kinds for the search work. The values are stored in the jobs table,
// and the first three also name a schedules row, so they never change.
const (
	KindFeedCheck     = "feed_check"
	KindGrabHeld      = "grab_held"
	KindSearchMissing = "search_missing"
	KindSearchAlbum   = "search_album"
	KindSearchSlot    = "search_slot"
	KindSearchSeason  = "search_season"
	// KindReleaseCheck lists the releases for a movie not in the Library yet.
	KindReleaseCheck = "release_check"
	// KindSendGroup sends a followed group's Release that waited for its Source's picks limit.
	KindSendGroup = "send_group"
	// KindGrab sends a chosen Release to a Downloader.
	KindGrab = "grab"
)
