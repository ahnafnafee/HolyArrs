package downloads

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// DownloadView is a Download in plain words for the movie page.
type DownloadView struct {
	ID       int64   `json:"id"`
	State    string  `json:"state"`
	Label    string  `json:"label"`
	Text     string  `json:"text"`
	Progress float64 `json:"progress"`
	Speed    int64   `json:"speed"`
	UpSpeed  int64   `json:"up_speed"`
	Seeds    int     `json:"seeds"`
	Peers    int     `json:"peers"`
	// Whole-swarm counts, when the Downloader reports them.
	SeedsTotal int    `json:"seeds_total,omitempty"`
	PeersTotal int    `json:"peers_total,omitempty"`
	ETA        *int64 `json:"eta,omitempty"`
	Active     bool   `json:"active"`
	// Seeding says a finished torrent is still shared in its Downloader.
	Seeding bool `json:"seeding,omitempty"`
	// Pack is set for a season pack fetched a few episodes at a time.
	Pack *PackRange `json:"pack,omitempty"`
}

// PackRange is the switched-on episodes of a season pack fetched a few at a
// time: the first and last episode numbers, how many are on and how many the
// pack holds.
type PackRange struct {
	From  int `json:"from"`
	To    int `json:"to"`
	Taken int `json:"taken"`
	Total int `json:"total"`
}

func packRangeOf(files []domain.PackFile) *PackRange {
	if len(files) == 0 {
		return nil
	}
	r := &PackRange{}
	for _, f := range files {
		r.Total += len(f.Eps)
		for _, e := range f.Eps {
			if !f.On {
				continue
			}
			r.Taken++
			if r.From == 0 || e < r.From {
				r.From = e
			}
			r.To = max(r.To, e)
		}
	}
	return r
}

// DownloadLabels are the words people see for Download states.
var DownloadLabels = map[string]string{
	"sent": "Sent", "queued": "Waiting its turn", "downloading": "Downloading", "stalled": "Stalled", "paused": "Paused in the Downloader",
	"finished": "Finished", "failed": "Failed", "vanished": "Removed outside HolyArrs", "seeding": "Finished, sharing", "cleaned": "Cleaned up",
}

func DownloadViewOf(d domain.Download) DownloadView {
	v := DownloadView{ID: d.ID, State: d.State, Label: DownloadLabels[d.State], Progress: d.Progress, Speed: d.Speed, UpSpeed: d.UpSpeed, Seeds: d.Seeds, Peers: d.Peers, ETA: d.ETA, Pack: packRangeOf(d.PackFiles)}
	switch d.State {
	case "sent":
		v.Text = "Sent to the Downloader; waiting for it to start."
	case "queued":
		v.Text = "The Downloader has it and will start it when there is room."
	case "downloading":
		v.Text = strconv.Itoa(int(d.Progress*100)) + "% done."
	case "paused":
		v.Text = "Someone paused it in the Downloader. HolyArrs waits."
	case "finished":
		v.Text = "Done; HolyArrs puts it in the library."
	}
	if d.StateReason != nil && *d.StateReason != "" && (d.State == "stalled" || d.State == "failed" || d.State == "vanished" ||
		d.State == "paused" && strings.HasPrefix(*d.StateReason, WaitingReason)) {
		r, n := utf8.DecodeRuneInString(*d.StateReason)
		v.Text = string(unicode.ToUpper(r)) + (*d.StateReason)[n:] + "."
	}
	switch d.State {
	case "sent", "queued", "downloading", "stalled", "paused":
		v.Active = true
	}
	return v
}
