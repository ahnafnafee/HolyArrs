package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/archive"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer/unrar"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ErrProgramsOnly is returned when the archives of a download held programs
// and no media, so the download was failed instead of imported.
var ErrProgramsOnly = errors.New("the download held programs instead of media; it was marked failed")

// programsOnly hands what the archives of a download held to OnUnpacked and
// says whether that ended the download. The answer can remove the files, so
// any doubt keeps the download with the import: media of any size, an archive
// that was not opened, or enough other files to be a video under a name not
// known here. It is not asked while files of a pack still come, since what is
// here then says nothing about the whole.
func (im *Importer) programsOnly(ctx context.Context, d domain.Download, root string, cands, unpacked []Candidate, drop func()) bool {
	if im.OnUnpacked == nil || len(unpacked) == 0 || replacementFrom(ctx) != nil {
		return false
	}
	opened, names := openedArchives(cands), map[string]bool{}
	loose := make([]Candidate, 0, len(cands))
	for _, c := range cands {
		if opened[strings.ToLower(c.Path)] {
			names[strings.ToLower(filepath.Base(c.Path))] = true
			continue
		}
		if fi, err := os.Stat(c.Path); err == nil {
			c.Size = max(c.Size, fi.Size()) // some Downloaders list no size
		}
		loose = append(loose, c)
	}
	var listed []Candidate
	for _, f := range d.FilesSeen {
		// Also a file the import refused to look at, which is not in cands.
		c := Candidate{Path: filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/")), Size: f.Size}
		if !names[strings.ToLower(filepath.Base(c.Path))] {
			listed = append(listed, c)
		}
	}
	size, mayBe := beside(root, loose)
	size2, mayBe2 := beside("", listed)
	if size = max(size, size2); mayBe || mayBe2 || size >= mediafiles.MinVideo {
		return false
	}
	held := make([]domain.SeenFile, 0, len(unpacked))
	for _, c := range unpacked {
		// What is in an archive inside the archive is not known.
		if isArchive(c.Path) || anyMedia(root, c) {
			return false
		}
		held = append(held, domain.SeenFile{Name: filepath.Base(c.Path), Size: c.Size, Progress: 1})
	}
	return im.OnUnpacked(ctx, d.ID, held, size, drop)
}

// anyMedia is fullMedia, with a track always counted: only videos have samples.
func anyMedia(root string, c Candidate) bool {
	return IsAudio(candidateExt(c.Path)) || fullMedia(root, c)
}

// beside looks at the files beside the opened archives: mayBe says one is, or
// may hold, what was asked for. size adds up, so a video cut in parts under a
// name not known here counts whole.
func beside(root string, files []Candidate) (size int64, mayBe bool) {
	for _, c := range files {
		mayBe = mayBe || isArchive(c.Path) || anyMedia(root, c)
		size += c.Size
	}
	return size, mayBe
}

// closedArchive matches archives and parts of split files that are never opened.
var closedArchive = regexp.MustCompile(`(?i)\.(zipx|cab|ace|arj|lzh|lha|zst|\d{3})$`)

// isArchive says whether name is an archive or a part of one, also of a kind
// that is not opened.
func isArchive(name string) bool {
	k, _ := archive.Of(name)
	return k != "" || unrar.IsVolume(name) || closedArchive.MatchString(filepath.Base(name))
}

// openedArchives lists the files unpackRars reads, by path in lower case: with
// a RAR set there the other kinds stay closed, and a part whose first part is
// missing is never read.
func openedArchives(cands []Candidate) map[string]bool {
	there := map[string]bool{}
	rars := false
	for _, c := range cands {
		there[strings.ToLower(c.Path)] = true
		rars = rars || unrar.IsVolume(c.Path) && unrar.IsFirstVolume(c.Path)
	}
	opened := map[string]bool{}
	for _, c := range cands {
		if unrar.IsVolume(c.Path) {
			if !unrar.IsFirstVolume(c.Path) {
				continue
			}
			for p := c.Path; p != "" && there[strings.ToLower(p)]; p = unrar.NextVolume(p) {
				opened[strings.ToLower(p)] = true
			}
			continue
		}
		k, first := archive.Of(c.Path)
		if rars || k == "" || !first {
			continue
		}
		low := strings.ToLower(c.Path)
		opened[low] = true
		if stem, ok := strings.CutSuffix(low, ".001"); ok {
			for n := 2; there[fmt.Sprintf("%s.%03d", stem, n)]; n++ {
				opened[fmt.Sprintf("%s.%03d", stem, n)] = true
			}
		}
	}
	return opened
}
