package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type mkvAudio struct {
	codec, language, name string
	channels              byte
}

// mkvWithAudio is the header of a Matroska video with these audio tracks.
func mkvWithAudio(tracks ...mkvAudio) string {
	el := func(id string, body string) string {
		return id + string([]byte{0x40 | byte(len(body)>>8), byte(len(body))}) + body
	}
	entries := el("\xae", el("\x83", "\x01")+el("\x86", "V_MPEGH/ISO/HEVC"))
	for _, a := range tracks {
		body := el("\x83", "\x02") + el("\x86", a.codec) + el("\x22\xb5\x9c", a.language) + el("\xe1", el("\x9f", string([]byte{a.channels})))
		if a.name != "" {
			body += el("\x53\x6e", a.name)
		}
		entries += el("\xae", body)
	}
	return el("\x1a\x45\xdf\xa3", el("\x42\x82", "matroska")) + el("\x18\x53\x80\x67", el("\x16\x54\xae\x6b", entries))
}

func setOriginal(t *testing.T, s *database.Store, titleID int64, language string) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE titles SET original_language = NULLIF(?, '') WHERE id = ?", language, titleID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func setInfo(t *testing.T, s *database.Store, fileID int64, info map[string]any) {
	t.Helper()
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE files SET media_info = json(?) WHERE id = ?", string(raw), fileID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

var dubFirst = []mkvAudio{
	{codec: "A_AAC", language: "hun", channels: 2},
	{codec: "A_AC3", language: "eng", channels: 2, name: "Director's Commentary"},
	{codec: "A_TRUEHD", language: "eng", channels: 8},
	{codec: "A_AC3", language: "eng", channels: 6},
}

// An import and Rename files give the same name for the same file, and the
// quality check reads the same track, whatever the release name says.
func TestImportAndRenameNameTheSameAudio(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	ns := mediafiles.NamingDefaults()
	ns.FilePattern = "{title} ({year}) [{audio} {audio_channels}]"
	if err := mediafiles.PutNamingSettings(ctx, s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		name, original, release string
		tracks                  []mkvAudio
		want                    string
	}{
		{"best track", "", "Dune.Part.Two.2024.2160p.WEB-DL.H.265-GRP", dubFirst, "[TrueHD 7.1]"},
		{"original language", "hu", "Dune.Part.Two.2024.2160p.WEB-DL.H.265-GRP", dubFirst, "[AAC 2.0]"},
		{"release name says another track", "en", "Dune.Part.Two.2024.2160p.WEB-DL.AAC2.0.H.265-GRP", dubFirst, "[TrueHD 7.1]"},
		{"release name says other channels", "en", "Dune.Part.Two.2024.2160p.WEB-DL.TrueHD.5.1.H.265-GRP", dubFirst, "[TrueHD 7.1]"},
		{"PCM beats AC3", "en", "Dune.Part.Two.2024.1080p.BluRay.x264-GRP",
			[]mkvAudio{{codec: "A_AC3", language: "eng", channels: 6}, {codec: "A_PCM/INT/LIT", language: "eng", channels: 2}}, "[PCM 2.0]"},
		{"Chinese codes", "cn", "Dune.Part.Two.2024.1080p.BluRay.x264-GRP",
			[]mkvAudio{{codec: "A_TRUEHD", language: "eng", channels: 8}, {codec: "A_AC3", language: "chi", channels: 6}}, "[AC3 5.1]"},
	} {
		setOriginal(t, s, id, c.original)
		src := filepath.Join(t.TempDir(), c.release+".mkv")
		writeFile(t, src, mkvWithAudio(c.tracks...))
		plan := importer.Plan([]importer.Candidate{{Path: src, Size: 5 << 30}}, importer.Target{LibraryPath: lf.Path, FolderName: "Dune - Part Two (2024)", TitleID: id,
			TitleName: "Dune: Part Two", Year: 2024, SlotIDs: []int64{1}, Naming: &ns, ReleaseName: c.release, OriginalLanguage: c.original})
		if len(plan) != 1 || !strings.Contains(plan[0].TargetPath, c.want) {
			t.Fatalf("%s: import plan %+v, want %s", c.name, plan, c.want)
		}

		// The copy in the Library, under another name, with what a scan reads.
		rel := "Dune - Part Two (2024)/copy" + string(rune('a'+i)) + ".mkv"
		f := putFile(t, s, lf, id, rel, c.release, "imported")
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), mkvWithAudio(c.tracks...))
		if checked, err := svc.CheckFiles(ctx, []int64{f.ID}, domain.System); err != nil || len(checked) != 1 {
			t.Fatalf("%s: check %+v %v", c.name, checked, err)
		}
		steps, err := PlanRename(ctx, s.Read(), []int64{id})
		if err != nil {
			t.Fatal(err)
		}
		renamed := ""
		for _, st := range steps {
			if st.FileID == f.ID {
				renamed = path.Base(st.To)
			}
		}
		if imported := filepath.Base(plan[0].TargetPath); renamed != imported {
			t.Errorf("%s: Rename files gives %q, the import %q", c.name, renamed, imported)
		}
		codec, _ := fileRow(t, s, f.ID).MediaInfo["audio_codec"].(string)
		if judged := mediafiles.JudgeName("0123456789abcdef", map[string]any{"container": "matroska", "video_codec": "hevc", "resolution": "2160p", "audio_codec": codec}); !strings.Contains(c.want, mediafiles.AudioLabel(codec)) || !strings.HasSuffix(judged, mediafiles.AudioLabel(codec)) {
			t.Errorf("%s: judged %q by %q, want the track of %s", c.name, judged, codec, c.want)
		}
		if err := s.Write(ctx, func(tx *sql.Tx) error { _, err := tx.Exec("DELETE FROM files WHERE id = ?", f.ID); return err }); err != nil {
			t.Fatal(err)
		}
	}
}

// A refresh that changes a movie's original language picks the main audio
// track of its files again, without reading them again.
func TestRefreshRepicksMainAudio(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	ctx := context.Background()
	setOriginal(t, s, id, "hu")
	rel := "Dune - Part Two (2024)/a.mkv"
	f := putFile(t, s, lf, id, rel, "Dune.Part.Two.2024.2160p.WEB-DL-GRP", "imported")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), mkvWithAudio(dubFirst...))
	setInfo(t, s, f.ID, importer.InspectFacts(filepath.Join(lf.Path, filepath.FromSlash(rel)), "hu"))
	old := putFile(t, s, lf, id, "Dune - Part Two (2024)/old.mkv", "Dune.Part.Two.2024.1080p.WEB-DL-GRP", "imported")
	setInfo(t, s, old.ID, map[string]any{"facts_version": 7, "audio_codec": "aac", "audio_channels": "2.0"})
	audio := func(id int64) string {
		info := fileRow(t, s, id).MediaInfo
		codec, _ := info["audio_codec"].(string)
		channels, _ := info["audio_channels"].(string)
		return codec + " " + channels
	}
	if got := audio(f.ID); got != "aac 2.0" {
		t.Fatalf("before: %s", got)
	}
	m := dune
	m.OriginalLanguage = "en"
	svc.Metadata = &metadata.Static{Movies: []metadata.Movie{m}}
	if _, err := svc.RefreshTitle(ctx, id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if got := audio(f.ID); got != "truehd 7.1" {
		t.Errorf("after the refresh: %s", got)
	}
	if got := audio(old.ID); got != "aac 2.0" {
		t.Errorf("facts with no track list changed: %s", got)
	}
}

// Change match to a movie in another language picks the main audio track of
// its files again.
func TestChangeMatchRepicksMainAudio(t *testing.T) {
	svc, s, lf, id := renameWorld(t)
	setOriginal(t, s, id, "hu")
	f := putFile(t, s, lf, id, "Dune - Part Two (2024)/a.mkv", "Dune.Part.Two.2024.2160p.WEB-DL-GRP", "imported")
	info := map[string]any{"audio_track_list": []map[string]any{
		{"codec": "aac", "channels": "2.0", "language": "hu", "extra": false},
		{"codec": "truehd", "channels": "7.1", "language": "en", "extra": false},
	}}
	mediafiles.SetMainAudio(info, "hu")
	setInfo(t, s, f.ID, info)
	m := dune
	m.IDs, m.OriginalLanguage = map[string]string{"tmdb": "999001"}, "en"
	svc.Metadata, svc.Queue = &metadata.Static{Movies: []metadata.Movie{m}}, jobs.New(s, jobs.Options{})
	if err := svc.ChangeMatch(context.Background(), id, "tmdb:999001", domain.System); err != nil {
		t.Fatal(err)
	}
	if got := fileRow(t, s, f.ID).MediaInfo; got["audio_codec"] != "truehd" || got["audio_channels"] != "7.1" {
		t.Errorf("after the change: %v %v", got["audio_codec"], got["audio_channels"])
	}
}
