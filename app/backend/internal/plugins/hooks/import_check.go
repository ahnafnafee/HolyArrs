package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ImportCheck is the hook a plugin answers on to look at a finished
// download before it is imported (sources.import-check): it says pass,
// review or reject. Like the other hooks it only ever answers; it can hold
// an import for as long as importCheckWait, never longer.
const ImportCheck = "import-check"

func init() { Scopes[ImportCheck] = "sources.import-check" }

// Answers a plugin may give.
const (
	CheckPass   = "pass"
	CheckReview = "review"
	CheckReject = "reject"
)

const (
	// importCheckWait is how long an import waits: fingerprinting an album
	// takes minutes.
	importCheckWait = 10 * time.Minute
	importCheckMax  = 100 // files and tracks sent
)

// ImportCheckTrack is one track of a music download.
type ImportCheckTrack struct {
	Disc    int    `json:"disc,omitempty"`
	Number  int    `json:"number,omitempty"`
	Title   string `json:"title"`
	Seconds int    `json:"seconds,omitempty"`
}

// ImportCheckFile is one file of the download, by the approved folder it
// sits in. A file outside every folder the plugin was given is not listed.
type ImportCheckFile struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
}

// ImportCheckJob is what the plugin is handed (op "check").
type ImportCheckJob struct {
	DownloadID int64              `json:"download_id"`
	ReleaseID  int64              `json:"release_id,omitempty"`
	Protocol   string             `json:"protocol,omitempty"`
	Kind       string             `json:"kind"`
	Title      string             `json:"title"`
	Artist     string             `json:"artist,omitempty"`
	Album      string             `json:"album,omitempty"`
	Tracks     []ImportCheckTrack `json:"tracks,omitempty"`
	Files      []ImportCheckFile  `json:"files,omitempty"`
}

// ImportCheckAnswer is the plugin's verdict.
type ImportCheckAnswer struct {
	Answer string `json:"answer"`
	Reason string `json:"reason,omitempty"`
}

// CheckImport asks plugin about one finished download. An answer that is
// not pass, review or reject is an error, never a pass.
func CheckImport(ctx context.Context, b *Broker, plugin string, job ImportCheckJob) (ImportCheckAnswer, error) {
	job.Tracks = job.Tracks[:min(len(job.Tracks), importCheckMax)]
	job.Files = job.Files[:min(len(job.Files), importCheckMax)]
	raw, err := b.Call(ctx, plugin, ImportCheck, "check", job, importCheckWait)
	if err != nil {
		return ImportCheckAnswer{}, err
	}
	var a ImportCheckAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		return ImportCheckAnswer{}, errors.New("the plugin's answer could not be read")
	}
	a.Answer = strings.ToLower(strings.TrimSpace(a.Answer))
	switch a.Answer {
	case CheckPass, CheckReview, CheckReject:
	default:
		return ImportCheckAnswer{}, errors.New("the plugin's answer was not pass, review or reject")
	}
	a.Reason = clip(a.Reason, 300)
	return a, nil
}
