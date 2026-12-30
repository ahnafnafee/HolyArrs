package importer

import (
	"slices"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// packReady keeps the files of a season pack fetched a few episodes at a time
// that may be placed: switched on, not skipped in the client and finished.
// waiting holds the Slots whose file is switched on but not finished yet. A
// pack file is found by name, else by its place in the torrent's file list (a
// file renamed in the client). A file skipped in the client or not listed at
// all never comes, so nothing waits for it. A normal download keeps every
// file but those switched off before they were finished.
func packReady(d domain.Download, dr domain.Downloader, early bool) ([]domain.SeenFile, map[int64]bool) {
	if early {
		return earlyReady(d), nil
	}
	if d.PackFiles == nil {
		return withoutSwitchedOff(d, dr), nil
	}
	off := map[int]bool{}
	waiting := map[int64]bool{}
	for _, f := range d.PackFiles {
		i := slices.IndexFunc(d.FilesSeen, func(s domain.SeenFile) bool { return s.Name == f.Name })
		if i < 0 && f.I >= 0 && f.I < len(d.FilesSeen) {
			i = f.I
		}
		switch {
		case i < 0:
		case !f.On:
			off[i] = true
		case d.FilesSeen[i].Priority != 0 && d.FilesSeen[i].Progress < 1:
			for _, s := range f.Slots {
				waiting[s] = true
			}
		}
	}
	var files []domain.SeenFile
	for i, f := range d.FilesSeen {
		if off[i] || f.Priority == 0 || f.Progress < 1 {
			continue
		}
		files = append(files, f)
	}
	return files, waiting
}

// tellsSwitchedOff are the Downloaders that say which files are switched off.
var tellsSwitchedOff = []string{"qbittorrent", "transmission", "deluge", "rtorrent"}

// switchedOff finds the files a person set to not download in the Downloader
// before they were finished: such a file never comes, but can lie there at its
// full size with holes in it. A list where nothing has a priority was not read
// from the Downloader, or is one an older HolyArrs stored without them; only
// qBittorrent's always had them, so there any progress will do.
func switchedOff(d domain.Download, dr domain.Downloader) func(domain.SeenFile) bool {
	tells := slices.Contains(tellsSwitchedOff, dr.Adapter) && slices.ContainsFunc(d.FilesSeen, func(f domain.SeenFile) bool {
		return f.Priority != 0 || f.Progress > 0 && dr.Adapter == "qbittorrent"
	})
	return func(f domain.SeenFile) bool { return tells && f.Priority == 0 && f.Progress < 1 }
}

// SwitchedOff says the file list names such a file.
func SwitchedOff(d domain.Download, dr domain.Downloader) bool {
	return slices.ContainsFunc(d.FilesSeen, switchedOff(d, dr))
}

// FileSwitchedOff says this file of the download's list is one.
func FileSwitchedOff(d domain.Download, dr domain.Downloader, f domain.SeenFile) bool {
	return switchedOff(d, dr)(f)
}

// switchedOffAt says file is one of them.
func switchedOffAt(d domain.Download, dr domain.Downloader, root, file string) bool {
	d.FilesSeen = slices.DeleteFunc(slices.Clone(d.FilesSeen), not(switchedOff(d, dr)))
	off, _ := candidates(root, d.FilesSeen)
	return slices.ContainsFunc(off, func(c Candidate) bool { return c.Path == file })
}

func not(is func(domain.SeenFile) bool) func(domain.SeenFile) bool {
	return func(f domain.SeenFile) bool { return !is(f) }
}

func withoutSwitchedOff(d domain.Download, dr domain.Downloader) []domain.SeenFile {
	return slices.DeleteFunc(slices.Clone(d.FilesSeen), switchedOff(d, dr))
}

// claimSet is what a download's size is measured from against the Release's
// claimed size. A season pack fetched a few episodes at a time holds only
// some of its files so far, so every file the client lists counts; a partial
// window is never read as a fake. Files left out because they were switched
// off count too.
func claimSet(d domain.Download, dr domain.Downloader, cands []Candidate, early bool) []Candidate {
	if d.PackFiles != nil || early {
		return seenCands(d)
	}
	d.FilesSeen = slices.DeleteFunc(slices.Clone(d.FilesSeen), not(switchedOff(d, dr)))
	return slices.Concat(cands, seenCands(d))
}
