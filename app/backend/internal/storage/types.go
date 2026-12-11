package storage

// Part ids; the screen words each one.
const (
	PartMetadata = "metadata"
	PartExplore  = "explore"
	PartHistory  = "history"
	PartArtwork  = "artwork"
	PartBackups  = "backups"
	PartLibrary  = "library"
)

// Part is one slice of the folder.
type Part struct {
	ID    string `json:"id"`
	Bytes int64  `json:"bytes"`
	Items int64  `json:"items"`
	// Clearable parts may be wiped, all or the last few days.
	Clearable bool `json:"clearable"`
	// Limit is the cap in bytes (0: none); DaysKept is how long History
	// keeps routine work (0: forever). Only the parts that have one set it.
	Limit    int64 `json:"limit,omitempty"`
	DaysKept *int  `json:"days_kept,omitempty"`
	// Detail splits the part (metadata by kind of answer).
	Detail []Detail `json:"detail,omitempty"`
}

// Detail is one line inside a part.
type Detail struct {
	Kind  string `json:"kind"`
	Items int64  `json:"items"`
	Bytes int64  `json:"bytes"`
}

// Report is the Storage screen.
type Report struct {
	Parts []Part `json:"parts"`
	// Total is every part together; DiskFree is what the folder's disk has
	// left (-1 when unknown).
	Total    int64 `json:"total"`
	DiskFree int64 `json:"disk_free"`
	// Reclaimable is what deleted rows left free inside the database files;
	// Compact gives it back to the disk.
	Reclaimable int64 `json:"reclaimable"`
	// ArtworkGB and MetadataMB are the limits set; the choices are fixed.
	ArtworkGB      int   `json:"artwork_gb"`
	ArtworkGBs     []int `json:"artwork_gb_choices"`
	MetadataMB     int   `json:"metadata_mb"`
	MetadataMBs    []int `json:"metadata_mb_choices"`
	HistoryRoutine int   `json:"history_routine_days"`
	HistoryOther   int   `json:"history_other_days"`
}

// Limits is the body of a limits change; a left-out field stays as it is.
type Limits struct {
	ArtworkGB      *int `json:"artwork_gb"`
	MetadataMB     *int `json:"metadata_mb"`
	HistoryRoutine *int `json:"history_routine_days"`
	HistoryOther   *int `json:"history_other_days"`
}
