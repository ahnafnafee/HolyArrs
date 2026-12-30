package library

// RemoveChoice is what a delete does besides taking the movie out of the
// Library. Both are off by default: files stay on disk, and lists may add
// the movie again.
type RemoveChoice struct {
	// An Arr may have already unlinked the file before asking us to delete it.
	arrFile               bool
	DeleteFiles           bool `json:"delete_files"`
	NeverAdd              bool `json:"never_add"`
	AcknowledgeProtection bool `json:"acknowledge_protection"`
	// Leftover lets a found file with a leftover reason go (RemoveLeftover).
	Leftover bool `json:"-"`
	// OnlyFolder refuses the delete when it would take a file from any other
	// Library folder (a clean-up rule for one folder).
	OnlyFolder *int64 `json:"-"`
	// InSight makes a delete nobody is watching (a clean-up rule) wait while
	// a File it takes is out of sight (outOfSight): then nothing changes.
	InSight bool `json:"-"`
}
