package library

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// AnotherVersion marks the scanned folder c, whose match is the title id
// already in the Library from another Library folder, to come in as another
// Version of it. A loose file, or a title with a Version in lf already,
// stays in_library. A match that is only a guess is unsure instead: a person
// says first whether the folder is that title.
func AnotherVersion(ctx context.Context, db Reader, c *AdoptCandidate, lf mediafiles.LibraryFolder, id int64, kind string) {
	c.Status, c.Why, c.TitleID = "in_library", "this "+kind+" is already in the Library in another folder", id
	vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id = ? ORDER BY id", id)
	doubt := matchDoubt(c)
	if doubt != "" {
		c.Match.TitleID = id
	}
	// A single file can't come in as a copy of its own: of a guess nothing is
	// picked, a sure one is at most an extra copy.
	single := c.Loose || c.Main != "" && c.Main == c.Folder
	switch {
	case single && doubt != "":
		c.Status, c.Why, c.TitleID, c.Others, c.Match = "unsure", doubt, 0, append([]AdoptMatch{*c.Match}, c.Others...), nil
		return
	case kind == "movie" && c.Main == "" || len(c.Videos) == 0:
		// Nothing to copy: a sure match stays in_library.
		if doubt != "" {
			c.Status, c.Why, c.TitleID = "no_video", "no video file in the folder; adopting adds the movie as missing", 0
			if kind == "show" {
				c.Why = "no video file in the folder; adopting adds the show with every episode missing"
			}
		}
		return
	case err != nil || c.Loose:
		return
	}
	label := cmp.Or(lf.Label, filepath.Base(lf.Path))
	if lf.DefaultPickRules != nil {
		var pr mediafiles.PickRules
		if database.Get(ctx, db, "pick_rules", *lf.DefaultPickRules, &pr) == nil && strings.EqualFold(pr.Name, mediafiles.FourKName) {
			label = mediafiles.FourKName
		}
	}
	for _, v := range vs {
		// A 4K or 1080p copy still waiting for its first file, in this Library
		// folder or under this name, is the one the folder brings.
		if !v.IsMain && (v.FourK || v.Label == PlainCopyLabel) && (v.LibraryFolderID == lf.ID || strings.EqualFold(v.Label, label)) && noFiles(ctx, db, v.ID) {
			c.replaces = v.ID
			continue
		}
		if v.LibraryFolderID == lf.ID {
			if doubt != "" {
				c.Status, c.Why, c.TitleID, c.replaces = "unsure", doubt, 0, 0
				return
			}
			c.Why = "this " + kind + " already has a Version in this Library folder; its videos are recorded as extra copies"
			c.extraOf = v
			return
		}
		if strings.EqualFold(v.Label, label) {
			label = cmp.Or(lf.Label, filepath.Base(lf.Path)) // a third folder on 4K Pick rules
		}
	}
	if doubt != "" {
		c.Status, c.Why, c.TitleID, c.replaces = "unsure", doubt, 0, 0
		return
	}
	if single {
		return
	}
	c.Status, c.Version = "version", label
	c.Why = fmt.Sprintf("this %s is already in the Library in another folder; adopting brings this folder in as its %s Version", kind, label)
}

// noFiles says the Version has never held a file.
func noFiles(ctx context.Context, db Reader, versionID int64) bool {
	files, err := database.Select[mediafiles.File](ctx, db, "files", "version_id = ? LIMIT 1", versionID)
	return err == nil && len(files) == 0
}

// pointCopy gives a copy that waits for its first file the folder found for
// it, and that folder's Pick rules when it has its own.
func pointCopy(ctx context.Context, s *database.Store, versionID, folderID int64, folder string, rules int64, by domain.Actor) (mediafiles.Version, error) {
	var v mediafiles.Version
	unlock, err := s.LockFilesCtx(ctx)
	if err != nil {
		return v, err
	}
	defer unlock()
	err = s.Write(ctx, func(tx *sql.Tx) error {
		if err := database.Get(ctx, tx, "versions", versionID, &v); err != nil {
			return err
		}
		v.LibraryFolderID, v.FolderName = folderID, folder
		if rules != 0 {
			v.PickRulesID = rules
		}
		return database.Update(tx, "versions", &v, by)
	})
	return v, err
}

// AdoptVersion brings folder in lf in as another Version of the title id,
// as AnotherVersion marked it, and links the files in it as a rescan does.
// Nothing on disk changes. A title AnotherVersion leaves in_library is an
// AlreadyAddedError, as adding it again would be, and so is a folder without a
// video: only the move from an old app (empty) brings a copy that waits for one.
func (s *Service) AdoptVersion(ctx context.Context, lf mediafiles.LibraryFolder, id int64, folder string, empty bool, by domain.Actor) error {
	c := AdoptCandidate{Folder: folder, Videos: ListVideosN(lf.Path, folder, 1)}
	if empty && len(c.Videos) == 0 {
		c.Videos = []AdoptVideo{{}}
	}
	AnotherVersion(ctx, s.Store.Read(), &c, lf, id, "title")
	if c.Status != "version" {
		if c.extraOf.ID != 0 && !c.Loose {
			if _, err := s.recordExtraCopies(ctx, lf, c.extraOf, folder, by); err != nil {
				return err
			}
			// Hard links and the parts of a split movie are left out.
			on, err := database.Select[mediafiles.File](ctx, s.Store.Read(), "files", "version_id = ? AND substr(relative_path, 1, length(?) + 1) = ? || '/' LIMIT 1", c.extraOf.ID, folder, folder)
			if err == nil && len(on) > 0 {
				return &ExtraCopiesError{TitleID: id}
			}
		}
		return &AlreadyAddedError{TitleID: id}
	}
	var rules int64
	if lf.DefaultPickRules != nil {
		rules = *lf.DefaultPickRules
	}
	var v mediafiles.Version
	var err error
	if c.replaces != 0 {
		v, err = pointCopy(ctx, s.Store, c.replaces, lf.ID, folder, rules, by)
	} else {
		v, err = AddVersion(ctx, s.Store, id, VersionInput{Label: c.Version, LibraryFolderID: lf.ID, FolderName: folder, ExistingFolder: true, PickRulesID: rules},
			s.DownloadFolders(ctx), s.now(), by)
	}
	if err != nil {
		return err
	}
	var t mediafiles.Title
	if database.Get(ctx, s.Store.Read(), "titles", id, &t) == nil {
		s.VersionEvent(ctx, t, "Added the "+v.Label+" Version", v, by)
	}
	_, err = s.RescanTitle(ctx, id, by)
	return err
}

// ExtraCopiesError says the folder is a second folder of a title already in
// this Library folder: its videos were recorded as extra copies of it.
type ExtraCopiesError struct{ TitleID int64 }

// InLibrary is the title the copies were recorded on.
func (e *ExtraCopiesError) InLibrary() int64 { return e.TitleID }

func (e *ExtraCopiesError) Error() string {
	return fmt.Sprintf("this title already has a folder in this Library folder (Title %d); its videos were recorded as extra copies", e.TitleID)
}

// folderInLibrary is the movie a folder of c brings in when it is in the
// Library already (0: it is not). A folder already in the Library (an import
// run again after a restart) counts as brought in, so its title is followed
// too; a movie in the Library from another Library folder gets this folder
// as another Version.
func (s *Service) folderInLibrary(ctx context.Context, lf mediafiles.LibraryFolder, c AdoptChoice, by domain.Actor) (int64, error) {
	if id, err := FolderTaken(ctx, s.Store.Read(), lf, c.Folder); err != nil || id != 0 {
		return id, err
	}
	id, err := TitleByTMDB(ctx, s.Store.Read(), c.TMDB)
	if err != nil || id == 0 {
		return id, err
	}
	if _, ok := mainMovieVideo(lf.Path, c.Folder); !ok && !c.FromMove {
		return id, &AlreadyAddedError{TitleID: id}
	}
	return id, s.AdoptVersion(ctx, lf, id, c.Folder, c.FromMove, by)
}

// recordExtraCopies records the videos of folder, a second folder of v's
// title in the same Library folder, as found files of v: shown as extra
// copies on the title, never renamed, moved or linked by HolyArrs. A show's
// go through the normal found-file pass, so an empty episode is filled
// and the rest get its reasons. Running it again adds nothing.
func (s *Service) recordExtraCopies(ctx context.Context, lf mediafiles.LibraryFolder, v mediafiles.Version, folder string, by domain.Actor) (int, error) {
	if folder == "" || folder == v.FolderName || !filepath.IsLocal(folder) {
		return 0, nil
	}
	if lf.Kind == "show" {
		v.FolderName = folder
		return s.showParts().RecordFound(ctx, lf, v, map[string]bool{}, by)
	}
	n := 0
	for _, vid := range withLookOnlyImages(lf, mediafiles.Version{FolderName: folder}, listVideos(lf.Path, folder)) {
		rel := strings.TrimPrefix(vid.Path, folder+"/")
		if movieExtraIn(folder, rel) || partFile(folder, rel) || s.linkedTwin(ctx, lf, v.ID, vid.Path) {
			continue
		}
		var exists int
		_ = s.Store.Read().QueryRowContext(ctx, "SELECT count(*) FROM files WHERE version_id = ? AND relative_path = ?", v.ID, vid.Path).Scan(&exists)
		if exists > 0 {
			continue
		}
		release := strings.TrimSuffix(filepath.Base(vid.Path), filepath.Ext(vid.Path))
		info, _ := InspectLibraryVideo(lf.Path, vid.Path, nil, false, mediafiles.OriginalLanguageOf(ctx, s.Store.Read(), v.ID))
		if info == nil {
			info = map[string]any{}
		}
		reason := "movie_more_than_one"
		f := &mediafiles.File{SlotIDs: []int64{}, VersionID: v.ID, RelativePath: vid.Path, Size: vid.Size, AddedAt: s.now(),
			Quality: mediafiles.OwnedQuality(release, info), MediaInfo: info, ReleaseName: &release, Origin: "found", PlacedBy: "none",
			Role: "main", State: "present", LeftoverReason: &reason}
		f.Languages = InspectedLanguages(info)
		if err := s.Store.Write(ctx, func(tx *sql.Tx) error { _, err := database.Insert(tx, "files", f, by); return err }); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// recordPlanCopies records the extra copies a scan found: each second
// folder of a title already in this Library folder.
func (s *Service) recordPlanCopies(ctx context.Context, lf mediafiles.LibraryFolder, p *AdoptPlan, by domain.Actor) {
	for i := range p.Folders {
		c := &p.Folders[i]
		if c.extraOf.ID == 0 || c.Loose {
			continue
		}
		if _, err := s.recordExtraCopies(ctx, lf, c.extraOf, c.Folder, by); err != nil {
			c.Why = "this title already has a Version in this Library folder; its videos could not be recorded (" + err.Error() + ")"
		}
	}
}

// partNumbered matches a video that is one part of a movie split over
// several files (cd1, disc 2, part.3, pt2): not a copy of it.
var partNumbered = regexp.MustCompile(`(?i)(^|[^a-z])(cd|disc|disk|part|pt)[ ._-]?\d`)

// partFile says the video at rel in a movie's folder is one numbered part
// of a split movie. A movie whose own name has a part number ("Part 2")
// is not split by it.
func partFile(folder, rel string) bool {
	return !partNumbered.MatchString(path.Base(folder)) && partNumbered.MatchString(strings.TrimSuffix(path.Base(rel), path.Ext(rel)))
}

// linkedTwin says the video at rel (relative to lf) is the same file on
// disk, a hard link, as one already linked in Version versionID.
func (s *Service) linkedTwin(ctx context.Context, lf mediafiles.LibraryFolder, versionID int64, rel string) bool {
	if strings.Contains(rel, "..") {
		return false
	}
	full := filepath.Join(lf.Path, filepath.FromSlash(rel))
	if !importer.InsideReal(lf.Path, full) {
		return false
	}
	fi, err := os.Stat(full)
	if err != nil {
		return false
	}
	rows, err := s.Store.Read().QueryContext(ctx, `SELECT relative_path FROM files WHERE version_id = ? AND origin != 'found' AND state = 'present' AND relative_path != ?`, versionID, rel)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var other string
		if rows.Scan(&other) != nil {
			return false
		}
		if oi, err := os.Stat(filepath.Join(lf.Path, filepath.FromSlash(other))); err == nil && os.SameFile(fi, oi) {
			return true
		}
	}
	return false
}
