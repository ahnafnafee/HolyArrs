package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// movieReleaseWorld is a movie download grabbed as rel whose files are
// named files (paths under the save folder), each holding body.
func movieReleaseWorld(t *testing.T, rel string, body []byte, files ...string) world {
	t.Helper()
	w, _, _ := upgradeWorld(t, relName, rel, "")
	if err := os.Remove(filepath.Join(w.dl, relName+".mkv")); err != nil {
		t.Fatal(err)
	}
	seen := make([]domain.SeenFile, len(files))
	for i, f := range files {
		b := body
		if i > 0 {
			b = body[:len(body)/2] // a smaller extra, so the first is the main file
		}
		put(t, filepath.Join(w.dl, filepath.FromSlash(f)), b)
		seen[i] = domain.SeenFile{Name: f, Size: int64(len(b))}
	}
	js, err := json.Marshal(seen)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET files_seen = ? WHERE id = ?", string(js), w.dlID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return w
}

func movieImported(t *testing.T, w world) mediafiles.File {
	t.Helper()
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil || imp.State != "done" {
		t.Fatalf("%v %+v", err, imp)
	}
	sl := slotOf(t, w)
	if sl.FileID == nil {
		t.Fatalf("nothing was placed: %+v", sl)
	}
	var f mediafiles.File
	if err := database.Get(context.Background(), w.s.Read(), "files", *sl.FileID, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestMovieImportReadsQualityFromRelease(t *testing.T) {
	body := make([]byte, 2048)
	for _, c := range []struct {
		name, rel string
		files     []string
		// what is recorded
		res                  int
		source, codec, group string
		release, path, step  string
		header               bool
	}{{
		name: "obfuscated file in the release's folder",
		rel:  "Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP", files: []string{"Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP/abc123.mkv"},
		res: 1080, source: "web_dl", codec: "h264", group: "GRP", release: "Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP",
		path: "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p WEB.mkv", step: "1080p_web",
	}, {
		// The file name gives the codec and group only; the release gives the rest.
		name: "file named without resolution or source",
		rel:  "Dune.Part.Two.2024.2160p.UHD.BluRay.x265.HDR-OTHER", files: []string{"Dune.Part.Two.2024.H264-GRP.mkv"},
		res: 2160, source: "bluray", codec: "h264", group: "GRP", release: "Dune.Part.Two.2024.2160p.UHD.BluRay.x265.HDR-OTHER",
		path: "Dune - Part Two (2024)/Dune - Part Two (2024) 2160p BluRay.mkv", step: "2160p_bluray",
	}, {
		// What the file name says for sure is kept over the release's word.
		name: "file name's quality wins",
		rel:  "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", files: []string{"Dune.Part.Two.2024.1080p.HDTV.x264-HOLYARRS.mkv"},
		res: 1080, source: "tv", codec: "h264", group: "HOLYARRS", release: "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS",
		path: "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p TV.mkv", step: "1080p_tv",
	}, {
		// The release may name more than this file, so the file keeps its own name.
		name: "two videos keep the file's own name",
		rel:  "Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP", files: []string{"Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP/abc123.mkv", "Dune.Part.Two.2024.1080p.WEB-DL.H264-GRP/def456.mkv"},
		res: 1080, source: "web_dl", codec: "h264", group: "GRP", release: "abc123",
		path: "Dune - Part Two (2024)/Dune - Part Two (2024) 1080p WEB.mkv", step: "1080p_web",
	}, {
		// No name gives a resolution, so the header's is recorded.
		name: "resolution from the header",
		rel:  "Dune.Part.Two.2024.WEB-DL-GRP", files: []string{"Dune.Part.Two.2024.H264-GRP.mkv"}, header: true,
		res: 1080, source: "web_dl", codec: "h264", group: "GRP", release: "Dune.Part.Two.2024.WEB-DL-GRP", step: "1080p_web",
	}} {
		t.Run(c.name, func(t *testing.T) {
			b := body
			if c.header {
				b = fixture(t, "intact.mkv", 0)
			}
			w := movieReleaseWorld(t, c.rel, b, c.files...)
			f := movieImported(t, w)
			if f.Quality.Resolution != c.res || f.Quality.Source != c.source || f.Quality.Codec != c.codec {
				t.Fatalf("quality %+v", f.Quality)
			}
			if f.ReleaseName == nil || *f.ReleaseName != c.release {
				t.Fatalf("release name %q, want %s", deref(f.ReleaseName), c.release)
			}
			if f.Group == nil || *f.Group != c.group {
				t.Fatalf("group %q, want %s", deref(f.Group), c.group)
			}
			if c.path != "" && f.RelativePath != c.path {
				t.Fatalf("placed as %s, want %s", f.RelativePath, c.path)
			}
			if f.MediaInfo["step"] != c.step {
				t.Fatalf("step %v, want %s", f.MediaInfo["step"], c.step)
			}
		})
	}
}

// A file named only "DV" in a "DV HDR10+" release is named for both at
// import, as Rename files names it from the release name afterwards.
func TestImportNamesReleaseHDR(t *testing.T) {
	ns := mediafiles.NamingDefaults()
	ns.RenameOnImport = true
	ns.FilePattern = "{title} [{hdr_type}]"
	rel := "Dune.Part.Two.2024.2160p.BluRay.DV.HDR10+.TrueHD.7.1.x265-GRP"
	src := "/dl/" + rel + "/Dune.Part.Two.2024.2160p.BluRay.DV.x265-GRP.mkv"
	mt := Target{TitleName: "Dune Part Two", Year: 2024, Naming: &ns, ReleaseName: rel, oneVideo: true}
	got := mt.fileName(releasename.Parse(filepath.Base(src), releasename.Hints{}), src)
	renamed := mediafiles.FileName(ns, mediafiles.FactsFrom("Dune Part Two", 2024, nil, releasename.Parse(rel, releasename.Hints{}), rel, ".mkv"))
	if got != "Dune Part Two [DV HDR10Plus].mkv" || got != renamed {
		t.Fatalf("import named %s, rename names %s", got, renamed)
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// A one-episode release is named for its HDR kinds like a movie; a season
// pack keeps each file's own name, so its file keeps the file's HDR kind.
func TestEpisodeImportReleaseHDR(t *testing.T) {
	src := "/dl/Show.S01E01.2160p.WEB-DL.DV.H265-GRP.mkv"
	p := releasename.Parse(filepath.Base(src), releasename.Hints{Show: true})
	for rel, want := range map[string]string{
		"Show.S01E01.2160p.WEB-DL.DV.HDR10+.H265-GRP": "dv hdr10plus",
		"Show.S01.2160p.WEB-DL.DV.HDR10+.H265-GRP":    "dv",
	} {
		_, got := ShowTarget{ReleaseName: rel, oneVideo: true}.episodeName(src, p)
		if g := strings.Join(got.HDR.Value, " "); g != want {
			t.Errorf("%s: hdr %q, want %q", rel, g, want)
		}
	}
}
