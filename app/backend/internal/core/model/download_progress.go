package model

// DownloadProgress is how far the downloads of an approved ask's own part
// are, all of them together. Names follow the Downloads screen.
type DownloadProgress struct {
	// Phase is the one furthest from done: waiting, downloading, stalled,
	// paused, waiting_to_import, importing, needs_a_decision or import_refused.
	Phase string `json:"phase"`
	// Downloads is how many downloads are counted.
	Downloads int `json:"downloads"`
	// Size, SizeLeft and SizeDone are bytes, left out while the size of one
	// of the downloads is not known.
	Size     int64 `json:"size,omitempty"`
	SizeLeft *int64 `json:"size_left,omitempty"`
	SizeDone *int64 `json:"size_done,omitempty"`
	// Progress goes from 0 to 1.
	Progress float64 `json:"progress"`
	// ETA is seconds until the last one is downloaded, left out when one of
	// them has no estimate.
	ETA *int64 `json:"eta,omitempty"`
}
