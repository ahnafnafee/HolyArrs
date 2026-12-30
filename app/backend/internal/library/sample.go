package library

import (
	"context"
	"io/fs"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// sampleMark says the word "sample" in a video's file name marks a clip: it
// stands outside the titles the file may carry, as in "Free Sample".
func sampleMark(n string, titles ...string) bool {
	inTitle, outside := releasename.SampleWord(scanName(n), titles...)
	return outside || !inTitle
}

// folderSampleMark is sampleMark for a video in a title's folder. The folders
// name the title ("F/Free Sample (2012)"), and names are other names it has.
func folderSampleMark(folder, n string, names []string) bool {
	titles := slices.Clone(names)
	for _, dir := range strings.Split(folder, "/") {
		title, _ := FolderName(strings.TrimSpace(reTMDBTag.ReplaceAllString(dir, "")))
		titles = append(titles, title)
	}
	return sampleMark(n, titles...)
}

// namesOf are the names a movie's files may carry.
func (s *Service) namesOf(ctx context.Context, titleID int64) []string {
	var t mediafiles.Title
	if database.Get(ctx, s.Store.Read(), "titles", titleID, &t) != nil {
		return nil
	}
	return append([]string{t.Name}, importer.OtherNames(t)...)
}

// looseSampleMark is sampleMark for a video that only its own name tells of.
// The word is part of the title when a year follows it and the file is too big
// for a clip, unless the title without it is one of the names beside it
// ("Heat.Sample.1995.mkv" by "Heat (1995)").
func looseSampleMark(n string, size int64, beside []string) bool {
	title, year := FolderName(scanName(n))
	if size < mediafiles.SampleBelow || year == 0 || strings.HasPrefix(strings.ToLower(n), "sample-") || sampleMark(n, title) {
		return true
	}
	whole := releasename.WholeName(title)
	plain := strings.TrimPrefix(strings.TrimSuffix(whole, " sample"), "sample ")
	return plain != whole && slices.ContainsFunc(beside, func(b string) bool {
		t, y := FolderName(scanName(b))
		return (y == 0 || y == year) && releasename.WholeName(t) == plain
	})
}

// entrySampleMark is looseSampleMark for a file among the entries of its folder.
func entrySampleMark(e fs.DirEntry, ents []fs.DirEntry) bool {
	fi, err := e.Info()
	if err != nil {
		return true
	}
	return looseSampleMark(e.Name(), fi.Size(), entryNames(ents))
}

func entryNames(ents []fs.DirEntry) []string {
	names := make([]string, len(ents))
	for i, e := range ents {
		names[i] = e.Name()
	}
	return names
}
