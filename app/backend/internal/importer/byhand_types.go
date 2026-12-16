package importer

// ByHandGuess is the match the server guesses for a by-hand file.
type ByHandGuess struct {
	TitleID    int64   `json:"title_id,omitempty"`
	TitleName  string  `json:"title_name,omitempty"`
	TitleKind  string  `json:"title_kind,omitempty"`
	Year       int     `json:"year,omitempty"`
	VersionID  int64   `json:"version_id,omitempty"`
	Season     *int    `json:"season,omitempty"`
	Episode    *int    `json:"episode,omitempty"`
	SlotID     int64   `json:"slot_id,omitempty"`
	HasFile    bool    `json:"has_file,omitempty"`
	Confidence float64 `json:"confidence"`
	Detail     string  `json:"detail,omitempty"`

	// Music: the album and track the file is, or Reason (a Music* word) when there is none.
	AlbumID   int64  `json:"album_id,omitempty"`
	AlbumName string `json:"album_name,omitempty"`
	AlbumYear int    `json:"album_year,omitempty"`
	Disc      int    `json:"disc,omitempty"`
	Track     int    `json:"track,omitempty"`
	TrackName string `json:"track_name,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// ByHandFile is one file found by a by-hand scan.
type ByHandFile struct {
	Path      string      `json:"path"`
	Name      string      `json:"name"`
	Size      int64       `json:"size"`
	Kind      string      `json:"kind"`
	Quality   string      `json:"quality,omitempty"`
	Guess     ByHandGuess `json:"guess"`
	Note      string      `json:"note,omitempty"`
	InLibrary bool        `json:"in_library,omitempty"`
	// The play length read from the file's headers, once asked for.
	lengthMS   int
	lengthRead bool
}

// ByHandScan is the result of scanning a path by hand.
type ByHandScan struct {
	Path  string       `json:"path"`
	Files []ByHandFile `json:"files"`
	More  bool         `json:"more"`
	// DeleteAtOnce: a file this import replaces is deleted for good, not
	// held in Recently deleted, so the screen can say so before it asks.
	DeleteAtOnce bool `json:"delete_at_once"`
}

// ByHandItem is one file the user chose to import by hand.
type ByHandItem struct {
	Path      string `json:"path"`
	SlotID    int64  `json:"slot_id"`
	TitleID   int64  `json:"title_id"`
	VersionID int64  `json:"version_id"`
	Season    *int   `json:"season"`
	Episode   *int   `json:"episode"`
	Mode      string `json:"mode"`
	// Replace puts the file in place of the one the Slot has; the old file
	// goes to the holding folder (Recently deleted).
	Replace bool `json:"replace"`

	// fromDownload is the download Review imports from: its file is read
	// where the download is, and the import is linked to it.
	fromDownload int64
}

// ByHandResult is the outcome of importing one by-hand item.
type ByHandResult struct {
	Path     string `json:"path"`
	Outcome  string `json:"outcome"`
	PlacedBy string `json:"placed_by,omitempty"`
	FellBack bool   `json:"fell_back,omitempty"`
	Target   string `json:"target,omitempty"`
	TitleID  int64  `json:"title_id,omitempty"`
	SlotID   int64  `json:"slot_id,omitempty"`
	FileID   int64  `json:"file_id,omitempty"`
	Error    string `json:"error,omitempty"`
}
