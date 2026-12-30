package arrapi

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const hookHash = "aabbccddeeff00112233445566778899aabbccdd"

// download adds a Download of a Release to the hook rig's Library.
func (h *hookRig) download(adapter, protocol, name, externalID, release string) int64 {
	h.t.Helper()
	src := h.exec(`INSERT INTO sources (created_at, created_by, updated_at, updated_by, name, protocol, format, url, state) VALUES (?, '{}', ?, '{}', ?, ?, 'torznab', 'http://x', 'disabled')`,
		pinStamp, pinStamp, "Site "+name, protocol)
	rel := h.exec(`INSERT INTO releases (created_at, created_by, updated_at, updated_by, source_id, name, link_ref, protocol, size, found_by) VALUES (?, '{}', ?, '{}', ?, ?, 'x', ?, 7000, 'hand_search')`,
		pinStamp, pinStamp, src, release, protocol)
	dl := h.exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url) VALUES (?, '{}', ?, '{}', ?, ?, ?, 'http://x')`,
		pinStamp, pinStamp, name, adapter, protocol)
	return h.exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, release_id, external_id, progress, state, started_by) VALUES (?, '{}', ?, '{}', ?, ?, ?, 1, 'finished', '{}')`,
		pinStamp, pinStamp, dl, rel, externalID)
}

// fileOn gives a Slot's file the facts an import records.
func (h *hookRig) fileOn(slot int64, info string) (id int64) {
	h.t.Helper()
	if err := h.st.Read().QueryRow("SELECT file_id FROM slots WHERE id = ?", slot).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	h.exec(`UPDATE files SET added_at = ?, release_name = 'Lab.Movie.2024.1080p.WEB-DL.x264-GRP', release_group = 'GRP', languages = '["en"]', media_info = ? WHERE id = ?`, pinStamp, info, id)
	return id
}

// oldFile adds the record of a copy an import replaced.
func (h *hookRig) oldFile(version int64, rel, state string) int64 {
	h.t.Helper()
	return h.exec(`INSERT INTO files (created_at, created_by, updated_at, updated_by, version_id, relative_path, size, added_at, quality, origin, placed_by, role, state)
		VALUES (?, '{}', ?, '{}', ?, ?, 900, ?, '{"resolution":720,"source":"web_dl"}', 'imported', 'hardlink', 'main', ?)`, pinStamp, pinStamp, version, rel, pinStamp, state)
}

// importFrom sets where an import's files came from and what they replaced.
func (h *hookRig) importFrom(imp, download, replaced int64, from, source string) {
	h.t.Helper()
	h.exec(`UPDATE imports SET download_id = NULLIF(?, 0), from_path = ?, plan = json_set(plan, '$[0].source_file', ?) WHERE id = ?`, download, from, source, imp)
	if replaced > 0 {
		h.exec(`UPDATE imports SET plan = json_set(plan, '$[0].replaces_file_id', ?) WHERE id = ?`, replaced, imp)
	}
}

const labInfo = `{"inspection_status":"complete","width":1920,"height":800,"audio_channels":"5.1","audio_codec":"eac3","video_codec":"h264","audio_languages":["en","ja"],"subtitle_languages":["es"]}`

func asJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func hasNull(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case map[string]any:
		for _, e := range x {
			if hasNull(e) {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if hasNull(e) {
				return true
			}
		}
	}
	return false
}

// An upgrade of a movie says all the old apps would: the new file, where it
// came from, the Download behind it and the copy it replaced.
func TestHookEvents_MovieImportWhole(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("radarr", "app", rc.srv.URL+"/hook", "s", func(m map[string]any) { m["onUpgrade"] = true })
	tests := len(rc.got())
	s := h.sender(true)
	dl := h.download("qbittorrent", "torrent", "My qBit", hookHash, "Lab.Movie.2024.1080p.WEB-DL.x264-GRP")
	old := h.oldFile(l.movieVer, ".holyarrs-replaced/2026-12-01/Lab Movie (2024)/old.mkv.1", "replaced")
	imp := h.placed(placeStep{slots: []int64{l.slots["movie"]}, version: l.movieVer, path: "Lab Movie (2024)/new.mkv", placed: true})
	h.importFrom(imp, dl, old, "/downloads/lab", "/downloads/lab/raw.mkv")
	id := h.fileOn(l.slots["movie"], labInfo)
	h.importEvent(s, l.movie, imp)
	calls := rc.got()[tests:]
	if len(calls) != 1 {
		t.Fatalf("calls: %+v", calls)
	}
	b := calls[0].body
	root := strings.TrimSuffix(b["movie"].(map[string]any)["folderPath"].(string), "/Lab Movie (2024)")
	delete(b, "movie")
	want := asJSON(t, fmt.Sprintf(`{"eventType":"Download","instanceName":%q,"applicationUrl":"","isUpgrade":true,
		"downloadClient":"My qBit","downloadClientType":"qBittorrent","downloadId":%q,
		"remoteMovie":{"tmdbId":693134,"title":"Lab Movie","year":2024},
		"release":{"releaseTitle":"Lab.Movie.2024.1080p.WEB-DL.x264-GRP","indexer":"Site My qBit","size":7000,"indexerFlags":[]},
		"customFormatInfo":{"customFormats":[],"customFormatScore":0},
		"movieFile":{"id":%d,"relativePath":"new.mkv","path":"%s/Lab Movie (2024)/new.mkv","quality":"WEBDL-1080p","qualityVersion":1,"releaseGroup":"GRP",
			"sceneName":"Lab.Movie.2024.1080p.WEB-DL.x264-GRP","indexerFlags":"0","size":5242880,"dateAdded":%q,"languages":[{"id":1,"name":"English"}],
			"mediaInfo":{"audioChannels":5.1,"audioCodec":"eac3","audioLanguages":["eng","jpn"],"height":800,"width":1920,"subtitles":["spa"],"videoCodec":"h264","videoDynamicRange":"","videoDynamicRangeType":""},
			"sourcePath":"/downloads/lab/raw.mkv"},
		"deletedFiles":[{"id":%d,"relativePath":"old.mkv","path":"%s/Lab Movie (2024)/old.mkv","quality":"WEBDL-720p","qualityVersion":1,"indexerFlags":"0","size":900,"dateAdded":%q,"languages":[],
			"recycleBinPath":"%s/.holyarrs-replaced/2026-12-01/Lab Movie (2024)/old.mkv.1"}]}`,
		AppName, strings.ToUpper(hookHash), id, root, pinStamp, old, root, pinStamp, root))
	if !reflect.DeepEqual(b, want) {
		got, _ := json.MarshalIndent(b, "", " ")
		w, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("got %s\nwant %s", got, w)
	}
}

// A show says the same of an episode, in Sonarr's shape: a release type, no
// flags, and a Usenet job's id as it is.
func TestHookEvents_ShowImportWhole(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("sonarr", "app", rc.srv.URL+"/hook", "s", nil)
	tests := len(rc.got())
	s := h.sender(true)
	dl := h.download("sabnzbd", "usenet", "Sab", "SABnzbd_nzo_ab12", "Lab.Show.S01.1080p.WEB-DL.x264-GRP")
	imp := h.placed(placeStep{slots: []int64{l.slots["e1"]}, version: l.mainVer, path: "Lab Show/Season 01/e1.mkv", placed: true})
	h.importFrom(imp, dl, 0, "/downloads/pack", "S01E01.mkv")
	h.fileOn(l.slots["e1"], labInfo)
	h.importEvent(s, l.show, imp)
	b := rc.got()[tests].body
	f, rel := b["episodeFile"].(map[string]any), b["release"].(map[string]any)
	if b["downloadId"] != "SABnzbd_nzo_ab12" || b["downloadClientType"] != "SABnzbd" || b["isUpgrade"] != false || rel["releaseType"] != "seasonPack" || rel["indexerFlags"] != nil ||
		!strings.HasSuffix(f["path"].(string), "/Lab Show/Season 01/e1.mkv") || f["sourcePath"] != "/downloads/pack/S01E01.mkv" || f["indexerFlags"] != nil || f["mediaInfo"] == nil {
		t.Fatalf("event: %v", b)
	}
	for _, k := range []string{"remoteMovie", "movieFile", "deletedFiles", "episodeFiles"} {
		if _, ok := b[k]; ok {
			t.Errorf("%s is sent for one episode", k)
		}
	}
}

// One file for two episodes names both single files it replaced, but never a
// file that stays in the Library for another episode; with replaced copies
// deleted at once, no place where they wait is named.
func TestHookEvents_ReplacedFiles(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("sonarr", "app", rc.srv.URL+"/hook", "s", func(m map[string]any) { m["onUpgrade"] = true })
	s := h.sender(true)
	one := h.oldFile(l.mainVer, ".holyarrs-replaced/2026-12-01/Lab Show/Season 01/e2.mkv", "replaced")
	two := h.oldFile(l.mainVer, ".holyarrs-replaced/2026-12-01/Lab Show/Season 01/e3.mkv", "gone")
	kept := h.oldFile(l.mainVer, "Lab Show/Season 01/e1e2.mkv", "present")
	send := func(more string, first int64) map[string]any {
		t.Helper()
		before := len(rc.got())
		imp := h.placed(placeStep{slots: []int64{l.slots["e2"], l.slots["e3"]}, version: l.mainVer, path: "Lab Show/Season 01/both.mkv", placed: true})
		h.importFrom(imp, 0, first, "/dl", "both.mkv")
		h.exec(`UPDATE imports SET plan = json_set(plan, '$[0].replaces_more', json(?)) WHERE id = ?`, more, imp)
		h.importEvent(s, l.show, imp)
		h.exec("DELETE FROM files WHERE relative_path LIKE '%both.mkv'")
		return rc.got()[before].body
	}
	paths := func(b map[string]any) (out []string) {
		l, _ := b["deletedFiles"].([]any)
		for _, f := range l {
			m := f.(map[string]any)
			out = append(out, fmt.Sprint(m["relativePath"], " ", m["recycleBinPath"] != nil))
		}
		return out
	}
	if got := paths(send(fmt.Sprintf("[%d]", two), one)); !reflect.DeepEqual(got, []string{"Season 01/e2.mkv true", "Season 01/e3.mkv true"}) {
		t.Errorf("two replaced files: %v", got)
	}
	// The other way round: two new files for one old double file.
	before := len(rc.got())
	imp := h.placed(placeStep{slots: []int64{l.slots["e2"]}, version: l.mainVer, path: "Lab Show/Season 01/n2.mkv", placed: true},
		placeStep{slots: []int64{l.slots["e3"]}, version: l.mainVer, path: "Lab Show/Season 01/n3.mkv", placed: true})
	h.exec(`UPDATE imports SET plan = json_set(plan, '$[0].replaces_file_id', ?, '$[1].replaces_file_id', ?) WHERE id = ?`, one, one, imp)
	h.importEvent(s, l.show, imp)
	if calls := rc.got()[before:]; len(calls) != 2 || len(paths(calls[0].body)) != 1 || len(paths(calls[1].body)) != 0 || calls[1].body["isUpgrade"] != true {
		t.Errorf("one old file for two new ones: %+v", calls)
	}
	b := send("[]", kept)
	if _, ok := b["deletedFiles"]; ok || b["isUpgrade"] != true {
		t.Errorf("a file that stays is named as deleted: %v", b)
	}
	rules := importer.DefaultFileRules()
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(context.Background(), h.st, rules, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := paths(send("[]", one)); !reflect.DeepEqual(got, []string{"Season 01/e2.mkv false"}) {
		t.Errorf("deleted at once: %v", got)
	}
}

// The file's own HDR and a proper's version are told.
func TestHookFileHDRAndProper(t *testing.T) {
	name := "Lab.Movie.2024.PROPER.2160p.WEB-DL.x265-GRP"
	f := mediafiles.File{RelativePath: "M/a.mkv", ReleaseName: &name, MediaInfo: map[string]any{"inspection_status": "partial", "hdr": "DV+HDR10"}}
	got := hookFileOf("radarr", f, "/lib", "M")
	if got.QualityVersion != 2 || got.MediaInfo.VideoDynamicRange != "HDR" || got.MediaInfo.VideoDynamicRangeType != "DV HDR10" || got.Path != "/lib/M/a.mkv" {
		t.Fatalf("%+v %+v", got, got.MediaInfo)
	}
	for _, c := range []struct {
		named      []string
		read, want string
	}{{nil, "", ""}, {[]string{"hdr10plus"}, "HDR10", "HDR10Plus"}, {[]string{"dv", "hdr10plus"}, "DV+HDR10", "DV HDR10Plus"}, {[]string{"hdr10plus"}, "", "HDR10Plus"},
		{[]string{"hdr10"}, "", "HDR10"}, {[]string{"hdr10"}, "HLG", "HLG"}, {[]string{"dv"}, "DV+HDR10", "DV HDR10"}} {
		f.Quality.HDR, f.MediaInfo = c.named, map[string]any{"inspection_status": "complete", "hdr": c.read}
		mi := hookFileOf("radarr", f, "/lib", "M").MediaInfo
		if mi.VideoDynamicRangeType != c.want || (mi.VideoDynamicRange == "HDR") != (c.want != "") {
			t.Errorf("%v read as %q: %q %q", c.named, c.read, mi.VideoDynamicRange, mi.VideoDynamicRangeType)
		}
	}
	f.MediaInfo = map[string]any{"inspection_status": "error", "hdr": "HDR10"}
	if hookFileOf("radarr", f, "/lib", "M").MediaInfo != nil {
		t.Fatal("a file that could not be read has media details")
	}
}

// What is not known is left out, never sent as null or empty: Pulsarr
// refuses a null, and an empty download id could pass for a real one.
func TestHookEvents_ImportUnknownLeftOut(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("radarr", "app", rc.srv.URL+"/hook", "s", func(m map[string]any) { m["onUpgrade"] = true })
	tests := len(rc.got())
	s := h.sender(true)
	imp := h.placed(placeStep{slots: []int64{l.slots["movie"]}, version: l.movieVer, path: "Lab Movie (2024)/a.mkv", placed: true})
	h.importFrom(imp, 0, 99999, "", "") // the replaced copy's record is gone
	h.importEvent(s, l.movie, imp)
	b := rc.got()[tests].body
	if hasNull(b) || b["isUpgrade"] != true || b["release"] == nil {
		t.Fatalf("event: %v", b)
	}
	for _, k := range []string{"downloadId", "downloadClient", "downloadClientType", "deletedFiles"} {
		if _, ok := b[k]; ok {
			t.Errorf("%s is sent", k)
		}
	}
	f := b["movieFile"].(map[string]any)
	for _, k := range []string{"sceneName", "releaseGroup", "mediaInfo", "sourcePath", "recycleBinPath"} {
		if _, ok := f[k]; ok {
			t.Errorf("movieFile.%s is sent", k)
		}
	}
	if _, ok := f["languages"].([]any); !ok {
		t.Errorf("languages: %v", f["languages"])
	}
}

// A 4K copy beside the main one is not the movie's file for these apps.
func TestHookEvents_MovieFourKNotSent(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("radarr", "app", rc.srv.URL+"/hook", "s", nil)
	tests := len(rc.got())
	s := h.sender(true)
	wide := h.exec(`INSERT INTO versions (created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
		SELECT created_at, '{}', updated_at, '{}', title_id, '4K', pick_rules_id, library_folder_id, 'Lab Movie 4K', 0 FROM versions WHERE id = ?`, l.movieVer)
	slot := h.exec(`INSERT INTO slots (created_at, created_by, updated_at, updated_by, item_id, version_id, state) SELECT created_at, '{}', updated_at, '{}', item_id, ?, 'wanted' FROM slots WHERE id = ?`, wide, l.slots["movie"])
	h.importEvent(s, l.movie, h.placed(placeStep{slots: []int64{slot}, version: wide, path: "Lab Movie 4K/a.mkv", placed: true}))
	if n := len(rc.got()) - tests; n != 0 {
		t.Fatalf("a 4K import sent %d events", n)
	}
}

// A sent download carries its id and client type, so an app can match it to
// the import that follows.
func TestHookEvents_GrabHasDownloadID(t *testing.T) {
	h := newHookRig(t)
	l := h.library()
	rc := newReceiver(t)
	h.addHook("radarr", "app", rc.srv.URL+"/hook", "s", func(m map[string]any) { m["onGrab"] = true })
	tests := len(rc.got())
	s := h.sender(true)
	dl := h.download("qbittorrent", "torrent", "My qBit", hookHash, "Lab.Movie.2024.1080p.WEB-DL.x264-GRP")
	if err := h.st.AddEvent(context.Background(), &domain.Event{Kind: "download_sent", TitleID: &l.movie, DownloadID: &dl, Data: map[string]any{"release": "Lab.Movie.2024.1080p.WEB-DL.x264-GRP", "downloader": "My qBit"}}); err != nil {
		t.Fatal(err)
	}
	s.wait()
	if b := rc.got()[tests].body; b["downloadId"] != strings.ToUpper(hookHash) || b["downloadClientType"] != "qBittorrent" {
		t.Fatalf("grab: %v", b)
	}
}

func TestHookReleaseType(t *testing.T) {
	for name, want := range map[string]string{
		"Lab.Show.S01E01.1080p.WEB-DL.x264-GRP": "singleEpisode", "Lab.Show.S01E01E02.1080p.WEB-DL.x264-GRP": "multiEpisode",
		"Lab.Show.S02.1080p.WEB-DL.x264-GRP": "seasonPack", "Lab.Show.2025.01.06.1080p.WEB-DL.x264-GRP": "singleEpisode", "": "unknown"} {
		if got := releaseTypeOf(name); got != want {
			t.Errorf("%q = %s, want %s", name, got, want)
		}
	}
}

func TestHookSourcePathAndID(t *testing.T) {
	for _, c := range [][3]string{{"/dl/x", "a.mkv", "/dl/x/a.mkv"}, {"/dl/x", "/dl/x/a.mkv", "/dl/x/a.mkv"}, {"", "a.mkv", "a.mkv"}, {"/dl", "", ""}} {
		if got := sourcePathOf(c[0], c[1]); got != c[2] {
			t.Errorf("sourcePathOf(%q, %q) = %q", c[0], c[1], got)
		}
	}
	for id, want := range map[string]string{hookHash: strings.ToUpper(hookHash), "SABnzbd_nzo_ab12": "SABnzbd_nzo_ab12", "12": "12", "": "", "a1b2c3d4e5f60718": "a1b2c3d4e5f60718"} {
		if got := arrDownloadID(id); got != want {
			t.Errorf("arrDownloadID(%q) = %q", id, got)
		}
	}
}
