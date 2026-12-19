package downloads

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// etaSlack is how far past its last estimate a torrent may still have been
// finishing when its Downloader dropped it.
const etaSlack = 30 * time.Second

// completeOnDisk reports whether a torrent its Downloader no longer lists
// finished there and left its files for the import. A client set to remove a
// torrent at a seed ratio it already meets (Deluge labels with a very low
// ratio, for example) drops it a few seconds after it finishes, often between
// two syncs, so the last sync may have seen it at 100% or still downloading.
//
// It counts only when the torrent was due to be done: last seen at 100%, or
// its last time estimate ran out before it went missing. A torrent removed by
// hand halfway is not, even when its files already have their full size on
// disk (sparse files do). The files are looked for in the last save folder,
// then in the folder the client moves finished files to (Deluge "move
// completed").
// It returns the folder the files are in, as the Downloader names it.
func (m *Manager) completeOnDisk(d domain.Download, dr domain.Downloader) (string, bool) {
	if dr.Protocol != "torrent" || d.SavePath == "" || len(d.FilesSeen) == 0 || !dueBy(d, m.missedSince(d.ID)) {
		return "", false
	}
	// The completed folder first: during a move, the files still in the old
	// folder are leaving it.
	for _, save := range []string{m.moveTarget(d.ID), d.SavePath} {
		if filesComplete(d.FilesSeen, save, dr.PathMap) {
			return save, true
		}
	}
	return "", false
}

// dueBy reports whether a download was done, or about to be, when it went
// missing: last seen at 100%, or still moving moments before with an estimate
// that ran out by then. A torrent seen long before it went missing (HolyArrs or
// the Downloader away, or stalled) proves nothing.
func dueBy(d domain.Download, missed time.Time) bool {
	if d.Progress >= 1 {
		return true
	}
	if d.ETA == nil || *d.ETA <= 0 || d.ProgressAt == nil || missed.IsZero() {
		return false
	}
	gap := missed.Sub(*d.ProgressAt)
	return gap >= 0 && gap <= time.Minute && time.Duration(*d.ETA)*time.Second <= gap+etaSlack
}

// filesComplete reports whether the listed files are in save at the size the
// client listed. A listed file that is not there counts only when the client
// said it was skipped (priority 0, from a client that reports priorities);
// otherwise the folder is not what the client finished, as is one with a file
// of another size. At least one video, audio or archive file must be there: a folder
// left with only an .nfo is not a finished download.
func filesComplete(files []domain.SeenFile, save string, pm []domain.PathMap) bool {
	if save == "" {
		return false
	}
	root, ok := domain.MapPath(save, pm)
	if !ok || !filepath.IsAbs(root) {
		return false
	}
	media, priorities := false, false
	for _, f := range files {
		priorities = priorities || f.Priority != 0
	}
	for _, f := range files {
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		p := filepath.Join(root, name)
		// The same check as the import: a name that leaves the save folder is never read.
		if name == "" || filepath.IsAbs(name) || !strings.HasPrefix(p, filepath.Clean(root)+string(filepath.Separator)) {
			return false
		}
		fi, err := os.Lstat(p)
		switch {
		case err != nil && priorities && f.Priority == 0:
			continue
		case err != nil:
			return false
		case !fi.Mode().IsRegular() || fi.Size() != f.Size:
			return false
		}
		media = media || mediaOrArchive(f.Name) || importer.IsVideoFile(p)
	}
	return media
}

// mediaOrArchive reports whether a file name is video, audio, a disc image or
// an archive part: something the import can use. The import itself decides
// on samples and sizes.
func mediaOrArchive(name string) bool {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	ext := strings.ToLower(path.Ext(strings.TrimRight(base, ". ")))
	k, _ := importer.ArchiveKind(base)
	return importer.IsMedia(ext) || ext == ".rar" || isRarPart(ext) || k != ""
}

// inFolder reports whether p is dir or inside it, for the client's own paths.
func inFolder(p, dir string) bool {
	clean := func(s string) string { return path.Clean(strings.ReplaceAll(s, `\`, "/")) }
	p, dir = clean(p), clean(dir)
	if strings.Contains(dir, ":") {
		// A Windows drive path: no case.
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	return dir != "." && (p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/"))
}
