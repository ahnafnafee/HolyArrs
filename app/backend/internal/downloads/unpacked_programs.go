package downloads

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// FailUnpacked fails a finished download whose archives held programs, given
// what they held, and the size of the other files beside them, once the importer
// found no media in it. Programs loose in a
// download fail it as soon as its file list is read; an archive only shows them
// once it is unpacked, and the download then ends by the same rules. It reports
// whether the download ended, and calls drop before its files are removed.
// A torrent somebody added in the Downloader, and a download the Library or a
// person still has a use for, are left alone.
func (m *Manager) FailUnpacked(ctx context.Context, downloadID int64, held []domain.SeenFile, beside int64, drop func()) bool {
	st := m.settings(ctx)
	if !st.failDangerous || !onlyPrograms(held, beside) {
		return false
	}
	var d domain.Download
	if err := database.Get(ctx, m.Store.Read(), "downloads", downloadID, &d); err != nil || !finishedState(d.State) || d.ReleaseID == nil {
		return false
	}
	if ok, err := mediafiles.NothingTaken(ctx, m.Store.Read(), d.ID, d.SlotIDs); err != nil || !ok {
		return false
	}
	var dr domain.Downloader
	if err := database.Get(ctx, m.Store.Read(), "downloaders", d.DownloaderID, &dr); err != nil || m.heldOutside(ctx, dr, d) {
		return false
	}
	files := make([]File, len(held))
	for i, f := range held {
		files[i] = File{Name: f.Name, Size: f.Size, Progress: f.Progress}
	}
	next, reason := d, fakeReason(files, dr.Protocol)
	next.State, next.StateReason = "failed", &reason
	st.unpacked = true
	drop()
	return m.failed(ctx, dr, d, next, st, domain.System)
}

// onlyPrograms says whether files hold a program and, with the other bytes
// beside them, too little else to be a video under a name not known here.
func onlyPrograms(files []domain.SeenFile, other int64) bool {
	programs := false
	for _, f := range files {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		if dangerousExt[strings.ToLower(path.Ext(strings.TrimRight(name, ". ")))] {
			programs = true
		} else {
			other += f.Size
		}
	}
	return programs && other < mediafiles.MinVideo
}

// firstNames lists up to five names and counts the rest: a program folder can
// hold a hundred, too many for a line in History or an alert.
func firstNames(names []string) string {
	const most = 5
	if len(names) <= most {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
}

// heldOutside says whether d follows a torrent that qBittorrent already held
// outside HolyArrs's categories when its Release was picked, or may do so.
func (m *Manager) heldOutside(ctx context.Context, dr domain.Downloader, d domain.Download) bool {
	if dr.Adapter != "qbittorrent" {
		return false
	}
	e, err := m.engine(ctx, dr)
	if err != nil {
		return true
	}
	j, err := e.Get(ctx, d.ExternalID)
	return err != nil || !ownCategory(dr.Categories(), j.Category)
}
