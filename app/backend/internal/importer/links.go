package importer

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// FollowLinks makes a symlink to a plain file count as that file:
// setups that stream media through a mounted filesystem keep their Library
// and downloads as links. Off by default; HOLYARRS_FOLLOW_LINKS=1 turns it on.
var FollowLinks = os.Getenv("HOLYARRS_FOLLOW_LINKS") == "1"

// LinksFollowed says whether symlinks to plain files count as those files:
// HOLYARRS_FOLLOW_LINKS is on, or a Downloader has a path pair that places
// links.
func LinksFollowed() bool { return FollowLinks || linkPairsOn.Load() }

// LinkedFile returns the target's info when p is a symlink to a plain file
// and links are followed.
func LinkedFile(p string) (os.FileInfo, bool) {
	if !LinksFollowed() || hasDotDot(p) {
		return nil, false
	}
	// The path must be absolute (it starts at its volume's root).
	p = filepath.Clean(p)
	if !strings.HasPrefix(p, filepath.VolumeName(p)+string(filepath.Separator)) {
		return nil, false
	}
	if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return nil, false
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, false
	}
	// A link into the data folder (database, keys) or straight into a
	// filesystem root is never a media file, nor is one whose target is
	// another kind of file than its name says (a .mkv link to a database).
	real, err := filepath.EvalSymlinks(p)
	if err != nil || UnsafeFolder(filepath.Dir(real), dataDir()) {
		return nil, false
	}
	if !strings.EqualFold(filepath.Ext(real), filepath.Ext(p)) && !inLinkTargets(real) {
		noteRefusedLink(p, real)
		return nil, false
	}
	return fi, true
}

// refusedLinks keeps the links already logged as refused, so a download
// retried every few minutes says why once instead of on every try.
var refusedLinks sync.Map

// noteRefusedLink logs, once per link, that a followed link was skipped
// because its target's name is another kind of file than the link's.
func noteRefusedLink(p, real string) {
	if _, seen := refusedLinks.LoadOrStore(p, struct{}{}); seen {
		return
	}
	log.Printf("importer: skipped the link %s: it points to %s, whose name is not the same kind of file; if that folder is a streaming mount, add it to HOLYARRS_LINK_TARGETS", p, real)
}

// LinkTargets are folders a followed link may point into whatever its
// target's name: streaming mounts (infinidysk, rclone-style stores) name
// their files by id, with no extension. HOLYARRS_LINK_TARGETS lists them,
// separated like PATH.
var LinkTargets = filepath.SplitList(os.Getenv("HOLYARRS_LINK_TARGETS"))

// inLinkTargets says whether real, a resolved path, is inside one of the
// LinkTargets. A filesystem root or a folder overlapping the data folder is
// never trusted, nor is a relative or missing one.
func inLinkTargets(real string) bool {
	for _, dir := range LinkTargets {
		if !filepath.IsAbs(dir) {
			continue
		}
		r, err := filepath.EvalSymlinks(dir)
		if err != nil || UnsafeFolder(r, dataDir()) {
			continue
		}
		if under(r, real) {
			return true
		}
	}
	return false
}

// hasDotDot says whether a path has a ".." part (with either separator).
func hasDotDot(p string) bool {
	for _, part := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == 0x5c }) {
		if part == ".." {
			return true
		}
	}
	return false
}

var linkDataDir atomic.Value

// SetDataDir tells the importer where HolyArrs keeps its own data, so a link
// into it is not taken for a media file.
func SetDataDir(dir string) { linkDataDir.Store(dir) }

func dataDir() string {
	d, _ := linkDataDir.Load().(string)
	return d
}

// DeadLink says whether p is a symlink whose target is not there, while
// links are followed: on a streaming drive, the mount it points into is down.
func DeadLink(p string) bool {
	if !LinksFollowed() {
		return false
	}
	if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	_, err := os.Stat(p)
	return errors.Is(err, fs.ErrNotExist)
}

// InsideRealFile is InsideReal for a file: a followed link only needs its
// folder inside root, since its target lives elsewhere by design.
func InsideRealFile(root, p string) bool {
	if _, ok := LinkedFile(p); ok {
		return insideReal(root, filepath.Dir(p))
	}
	return insideReal(root, p)
}

// sameLinkTarget says whether target is a link that resolves to the same
// file as the link src: one placed by an earlier import of src.
func sameLinkTarget(src, target string) bool {
	if fi, err := os.Lstat(target); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	a, err := filepath.EvalSymlinks(src)
	if err != nil {
		return false
	}
	b, err := filepath.EvalSymlinks(target)
	return err == nil && a == b
}

// placeLink puts a new link at target pointing where src's link resolves.
func placeLink(src, target string) error {
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
		return err
	}
	return os.Symlink(real, target)
}

// linkPairsOn is set once a Downloader has a path pair that places links:
// the Library then holds links, and they must count as its files.
var linkPairsOn atomic.Bool

// NoteLinkPairs turns link following on when any of the Downloaders has a
// path pair that places links. It never turns it off again: links already
// placed stay in the Library.
func NoteLinkPairs(drs []domain.Downloader) {
	for _, d := range drs {
		if domain.HasLinkPair(d.PathMap) {
			linkPairsOn.Store(true)
			return
		}
	}
}

// markLinks marks the steps whose download sits in a path pair that places
// links. Such a file is never moved, hardlinked or copied.
func markLinks(plan []mediafiles.PlanStep, dr domain.Downloader) {
	if !domain.HasLinkPair(dr.PathMap) {
		return
	}
	NoteLinkPairs([]domain.Downloader{dr})
	for i := range plan {
		st := &plan[i]
		if st.Method == "hardlink" && domain.InLinkPair(st.SourceFile, dr.PathMap) {
			st.Symlink, st.Move = true, false
		}
	}
}

// placeSymlink puts a link at target that holds src's absolute path. src
// itself may be a link; the new link points at the name the Downloader
// gave, so a remounted drive still resolves.
func placeSymlink(s mediafiles.PlanStep) mediafiles.PlaceResult {
	r := mediafiles.PlaceResult{SourceFile: s.SourceFile, PlacedBy: "none"}
	src, err := filepath.Abs(s.SourceFile)
	if err == nil {
		_, err = os.Stat(src)
	}
	if err != nil && DeadLink(src) {
		r.Outcome, r.Error = "refused", deadLinkWhy
		return r
	}
	if err != nil {
		r.Outcome, r.Error = "failed", placeWhy(err, err.Error(), s.SourceFile)
		return r
	}
	if to, err := os.Readlink(s.TargetPath); err == nil {
		if to == src {
			r.Outcome, r.PlacedBy, r.Linked = "placed", "copy", true
			return r
		}
		r.Outcome, r.Error = "refused", targetTakenWhy
		return r
	} else if _, err := os.Lstat(s.TargetPath); err == nil {
		r.Outcome, r.Error = "refused", targetTakenWhy
		return r
	}
	if err := os.MkdirAll(filepath.Dir(s.TargetPath), 0o777); err != nil {
		r.Outcome, r.Error = "failed", placeWhy(err, err.Error(), s.SourceFile)
		return r
	}
	if err := os.Symlink(src, s.TargetPath); err != nil {
		r.Outcome, r.Error = "failed", "could not place a link: "+err.Error()
		return r
	}
	// placed_by has no link kind; Linked tells it apart from a real copy.
	r.Outcome, r.PlacedBy, r.Linked = "placed", "copy", true
	return r
}

// linkStep settles a link source before the plain-file checks: a dead
// link is refused, and a link already placed at the target is done.
func linkStep(s mediafiles.PlanStep, isLink bool, r mediafiles.PlaceResult) (mediafiles.PlaceResult, bool) {
	if DeadLink(s.SourceFile) {
		r.Outcome, r.Error = "refused", deadLinkWhy
		return r, true
	}
	if isLink && sameLinkTarget(s.SourceFile, s.TargetPath) {
		// Import again after the link was placed: it is there already.
		r.Outcome, r.PlacedBy = "placed", "copy"
		return r, true
	}
	return r, false
}
