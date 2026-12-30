package library

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

func TestVideoFactsUnchanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "movie.mkv")
	if err := os.WriteFile(p, []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	info := map[string]any{
		"inspection_size":     fi.Size(),
		"inspection_modified": strconv.FormatInt(fi.ModTime().UnixNano(), 10),
	}
	if !videoFactsUnchanged(info, fi) {
		t.Fatal("expected matching size and mtime to be unchanged")
	}
	info["inspection_size"] = fi.Size() + 1
	if videoFactsUnchanged(info, fi) {
		t.Fatal("expected different size to be treated as changed")
	}
	info["inspection_size"] = fi.Size()
	info["inspection_modified"] = "0"
	if videoFactsUnchanged(info, fi) {
		t.Fatal("expected different mtime to be treated as changed")
	}
}

// A file whose name facts name another resolution than its header is judged
// again by a rescan even when it did not change, but only when it is a file
// of the Library: a link is left alone while links are not followed, and so
// is a file behind a folder link that leads out of the Library folder.
func TestRescanUnchangedKeepsTheLinkCheck(t *testing.T) {
	old := importer.FollowLinks
	defer func() { importer.FollowLinks = old }()
	for _, c := range []struct {
		name          string
		link          string // what is a link: "", "file" or "folder"
		follow, judge bool
	}{
		{"plain file", "", false, true},
		{"link, not followed", "file", false, false},
		{"link, followed", "file", true, true},
		{"folder link out of the Library", "folder", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			importer.FollowLinks = c.follow
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			dir := filepath.Join(lf.Path, "Heat (1995)")
			p := filepath.Join(dir, "Heat (1995).mkv")
			writeInspectionMP4(t, p)
			svc := &Service{Store: s, Metadata: adoptTMDB, Now: func() time.Time { return now }}
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt: %+v %v", res, err)
			}
			out := filepath.Join(t.TempDir(), "elsewhere")
			switch c.link {
			case "folder":
				if err := os.Rename(dir, out); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(out, dir); err != nil {
					t.Skip("no symlinks here:", err)
				}
			case "file":
				if err := os.Rename(p, out+".mkv"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(out+".mkv", p); err != nil {
					t.Skip("no symlinks here:", err)
				}
			}
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			fid := *slotsOf(t, s, res[0].TitleID)[0].FileID
			runSQL(t, s, `UPDATE files SET release_name = 'Heat.1995.1080p.BluRay-GRP',
				media_info = json_set(media_info, '$.resolution', '2160p', '$.inspection_size', ?, '$.inspection_modified', ?) WHERE id = ?`,
				fi.Size(), strconv.FormatInt(fi.ModTime().UnixNano(), 10), fid)
			// No header is due to be read again, so only the unchanged check decides.
			left := 0
			if err := svc.rescanFolderChunked(ctx, lf.ID, &RescanResult{}, &left, domain.System); err != nil {
				t.Fatal(err)
			}
			f := fileRow(t, s, fid)
			if judged := *f.ReleaseName == "Heat (1995)"; judged != c.judge || f.State != "present" {
				t.Errorf("judged %v, want %v (release name %q, state %s)", judged, c.judge, *f.ReleaseName, f.State)
			}
		})
	}
}
