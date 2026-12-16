package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// RelinkFolder points a Version at the folder its title now has on disk,
// after it was renamed or moved outside HolyArrs. The Version's files keep
// their names and follow the new folder, then the title is scanned again so
// the ones found there are present again. Nothing on disk changes.
func (s *Service) RelinkFolder(ctx context.Context, titleID, versionID int64, folder string, by domain.Actor) (RescanResult, error) {
	if err := s.relinkFolder(ctx, titleID, versionID, folder, by); err != nil {
		return RescanResult{}, err
	}
	return s.RescanTitle(ctx, titleID, by)
}

func (s *Service) relinkFolder(ctx context.Context, titleID, versionID int64, folder string, by domain.Actor) error {
	unlock := s.Store.LockFiles()
	defer unlock()
	v, err := versionOf(ctx, s.Store.Read(), titleID, versionID)
	if err != nil {
		return err
	}
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return err
	}
	if t.State == "removed" {
		return fmt.Errorf("%w: choose a title in the Library", ErrCopyChoice)
	}
	if v.SharedFolder || v.FolderName == "" {
		return fmt.Errorf("%w: this Version has no folder of its own to point elsewhere", ErrCopyChoice)
	}
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, s.Store.Read(), "library_folders", v.LibraryFolderID, &lf); err != nil {
		return err
	}
	next := path.Clean(strings.ReplaceAll(strings.TrimSpace(folder), `\`, "/"))
	if next == "." || !filepath.IsLocal(filepath.FromSlash(next)) {
		return fmt.Errorf("%w: type the folder's name as it is inside %s", ErrCopyChoice, lf.Path)
	}
	root := filepath.Clean(lf.Path)
	abs := filepath.Join(root, filepath.FromSlash(next))
	if !strings.HasPrefix(abs, strings.TrimRight(root, `/`)+string(filepath.Separator)) {
		return fmt.Errorf("%w: type the folder's name as it is inside %s", ErrCopyChoice, lf.Path)
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() || !importer.InsideReal(lf.Path, abs) {
		return fmt.Errorf("%w: there is no folder %q inside %s", ErrCopyChoice, next, lf.Path)
	}
	old := v.FolderName
	if next == old {
		return nil
	}
	// The Version's own folder in another case is not another title's.
	taken, err := mediafiles.VersionFolderTaken(ctx, s.Store.Read(), lf.ID, next)
	if err != nil {
		return err
	}
	if taken && !strings.EqualFold(next, old) {
		return fmt.Errorf("%w: another title already uses the folder %q", ErrCopyChoice, next)
	}
	if nested, err := mediafiles.VersionFolderNested(ctx, s.Store.Read(), lf.ID, v.ID, next); err != nil {
		return err
	} else if nested {
		return fmt.Errorf("%w: the folder %q holds or sits inside another title's folder", ErrCopyChoice, next)
	}
	now := database.FormatTime(s.now())
	return s.Store.Write(ctx, func(tx *sql.Tx) error {
		return mediafiles.RelinkVersionFolderTx(tx, v.ID, old, next, now, ActorText(by))
	})
}

// RelinkCandidate is a folder a renamed Version may now be in: Found counts
// its missing files that are there under the same names.
type RelinkCandidate struct {
	Folder string `json:"folder"`
	Found  int    `json:"found"`
}

// RelinkCandidates lists the folders beside a Version's old one that no
// other title uses and that hold its missing files, best first, or whose
// name holds the title's name when it has none. The person still picks.
func (s *Service) RelinkCandidates(ctx context.Context, titleID, versionID int64) ([]RelinkCandidate, int, error) {
	v, err := versionOf(ctx, s.Store.Read(), titleID, versionID)
	if err != nil {
		return nil, 0, err
	}
	var t mediafiles.Title
	if err := database.Get(ctx, s.Store.Read(), "titles", titleID, &t); err != nil {
		return nil, 0, err
	}
	if t.State == "removed" || v.SharedFolder || v.FolderName == "" {
		return []RelinkCandidate{}, 0, nil
	}
	missing, err := mediafiles.VersionMissingPaths(ctx, s.Store.Read(), v.ID)
	if err != nil {
		return nil, 0, err
	}
	out, _, err := s.relinkCandidates(ctx, t, v, missing, nil)
	if err != nil {
		return nil, 0, err
	}
	n, err := mediafiles.VersionMissingCount(ctx, s.Store.Read(), v.ID)
	return out, n, err
}

// relinkCandidates lists the folders beside v's old one that hold its
// missing files (or carry t's name when none are under the old folder),
// best first, at most 10, and how many missing files are under the old
// folder. dirs, when not nil, keeps each folder listing for the next call.
func (s *Service) relinkCandidates(ctx context.Context, t mediafiles.Title, v mediafiles.Version, missing []string, dirs map[string][]os.DirEntry) ([]RelinkCandidate, int, error) {
	out := []RelinkCandidate{}
	var lf mediafiles.LibraryFolder
	if err := database.Get(ctx, s.Store.Read(), "library_folders", v.LibraryFolderID, &lf); err != nil {
		return nil, 0, err
	}
	// Each missing file's path under the old folder.
	var rest []string
	pre := v.FolderName + "/"
	for _, p := range missing {
		if len(p) > len(pre) && strings.EqualFold(p[:len(pre)], pre) {
			rest = append(rest, p[len(pre):])
		}
	}
	parent := path.Dir(v.FolderName)
	listed := filepath.Join(lf.Path, filepath.FromSlash(parent))
	entries, ok := dirs[listed]
	if !ok {
		var err error
		if entries, err = os.ReadDir(listed); err != nil {
			return out, len(rest), nil
		}
		if dirs != nil {
			dirs[listed] = entries
		}
	}
	want, alt := nameWords(t.Name), nameWords(t.SearchName())
	seen := 0
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if seen++; seen > 20000 {
			break
		}
		cand := path.Join(parent, e.Name())
		if cand == v.FolderName {
			continue
		}
		dir := filepath.Join(lf.Path, filepath.FromSlash(cand))
		// One missing file must be there before the rest are counted: a big
		// Library folder costs one look per folder.
		has := func(r string) bool {
			fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(r)))
			return err == nil && !fi.IsDir()
		}
		found := 0
		if len(rest) > 0 && !has(rest[0]) && (len(rest) < 2 || !has(rest[len(rest)-1])) {
			continue
		}
		for _, r := range rest {
			if has(r) {
				found++
			}
		}
		if found == 0 && (len(rest) > 0 || strings.TrimSpace(want) == "" || (!strings.Contains(nameWords(e.Name()), want) && !strings.Contains(nameWords(e.Name()), alt))) {
			continue
		}
		if !importer.InsideReal(lf.Path, dir) {
			continue
		}
		if taken, err := mediafiles.VersionFolderTaken(ctx, s.Store.Read(), lf.ID, cand); err != nil {
			return nil, 0, err
		} else if taken && !strings.EqualFold(cand, v.FolderName) {
			continue
		}
		if nested, err := mediafiles.VersionFolderNested(ctx, s.Store.Read(), lf.ID, v.ID, cand); err != nil {
			return nil, 0, err
		} else if nested {
			continue
		}
		out = append(out, RelinkCandidate{Folder: cand, Found: found})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Found != out[j].Found {
			return out[i].Found > out[j].Found
		}
		return out[i].Folder < out[j].Folder
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out, len(rest), nil
}

// nameWords is a name in lower case with only its letters and digits, one
// space between words: "Dune: Part Two (2024)" and "dune.part.two" meet.
func nameWords(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c > 127)
	}), " ") + " "
}
