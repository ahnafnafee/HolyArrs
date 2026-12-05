package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// packTorrent is a v1 torrent with a folder of three files, one in a subfolder.
var packTorrent = []byte("d4:infod5:filesl" +
	"d6:lengthi100e4:pathl9:extra.nfoee" +
	"d6:lengthi5000e4:pathl8:show.mkvee" +
	"d6:lengthi20e4:pathl7:Samples10:sample.mkvee" +
	"e4:name4:Packee")

func TestTorrentFileList(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		want []ReleaseFile
	}{
		"one file":  {"d4:infod6:lengthi7e4:name5:a.mkvee", []ReleaseFile{{"a.mkv", 7}}},
		"pack":      {string(packTorrent), []ReleaseFile{{"show.mkv", 5000}, {"extra.nfo", 100}, {"Samples/sample.mkv", 20}}},
		"utf8 name": {"d4:infod6:lengthi1e4:name1:x10:name.utf-85:b.mkvee", []ReleaseFile{{"b.mkv", 1}}},
		"v2 tree":   {"d4:infod9:file treed4:Demod5:a.mkvd0:d6:lengthi9eee5:b.srtd0:d6:lengthi3eeeeee4:name4:Demoee", []ReleaseFile{{"Demo/a.mkv", 9}, {"Demo/b.srt", 3}}},
		"control":   {"d4:infod6:lengthi1e4:name6:a\x01.mkvee", []ReleaseFile{{"a.mkv", 1}}},
		"direction": {"d4:infod6:lengthi1e4:name11:a‮vkm.exeee", []ReleaseFile{{"avkm.exe", 1}}},
		"padding":   {"d4:infod5:filesld6:lengthi9e4:pathl5:a.mkveed4:attr1:p6:lengthi3e4:pathl4:.pad1:3eed6:lengthi2e4:pathl4:.pad1:2eeee4:name1:xee", []ReleaseFile{{"a.mkv", 9}}},
		"bad path":  {"d4:infod5:filesld6:lengthi1e4:pathleee4:name1:xee", nil},
		"negative":  {"d4:infod6:lengthi-1e4:name1:xee", nil},
		"no info":   {"d3:fooi1ee", nil},
		"html page": {"<html>limit reached</html>", nil},
		"empty":     {"", nil},
	} {
		got, err := torrentFileList([]byte(tc.in))
		if tc.want == nil {
			if err == nil {
				t.Errorf("%s: got %+v, want no list", name, got)
			}
			continue
		}
		if err != nil || len(got) != len(tc.want) {
			t.Errorf("%s: got %+v %v, want %+v", name, got, err, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: file %d = %+v, want %+v", name, i, got[i], tc.want[i])
			}
		}
	}
}

func TestReleaseFilesReadsTheTorrent(t *testing.T) {
	publicFileServer(t, packTorrent)
	w, m := grabWorld(t, "http://public.example/x.torrent", nil)
	w.exec(t, "UPDATE releases SET protocol = 'torrent'")
	got, err := m.ReleaseFiles(context.Background(), w.relID)
	if err != nil || got.Reason != "" || got.Total != 3 || got.Files[0].Path != "show.mkv" {
		t.Fatalf("got %+v %v", got, err)
	}
	if len(w.fake.added) != 0 {
		t.Fatalf("a file list sent something to the Downloader: %+v", w.fake.added)
	}
}

func TestReleaseFilesCapsLongLists(t *testing.T) {
	var b strings.Builder
	b.WriteString("d4:infod5:filesl")
	for i := 0; i < releaseFilesMax+20; i++ {
		b.WriteString("d6:lengthi1e4:pathl5:a.jpgee")
	}
	b.WriteString("e4:name1:xee")
	publicFileServer(t, []byte(b.String()))
	w, m := grabWorld(t, "http://public.example/x.torrent", nil)
	w.exec(t, "UPDATE releases SET protocol = 'torrent'")
	got, err := m.ReleaseFiles(context.Background(), w.relID)
	if err != nil || got.Total != releaseFilesMax+20 || len(got.Files) != releaseFilesMax {
		t.Fatalf("total %d shown %d %v", got.Total, len(got.Files), err)
	}
}

// Every case with no list answers why, and never reaches the site when it must not.
func TestReleaseFilesSaysWhyThereIsNoList(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/magnet" {
			http.Redirect(w, r, "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("<html>daily limit</html>"))
	}))
	t.Cleanup(srv.Close)
	fakeDNS(t, map[string]string{"public.example": hostPort(t, srv)}, true)
	for name, tc := range map[string]struct {
		link, protocol, sql string
		fetch               bool
		want                string
	}{
		"usenet":      {"http://public.example/x.nzb", "usenet", "", false, "usenet"},
		"magnet":      {"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567", "torrent", "", false, "magnet"},
		"to magnet":   {"http://public.example/magnet", "torrent", "", true, "magnet"},
		"not torrent": {"http://public.example/page", "torrent", "", true, "not_torrent"},
		"grab limit":  {"http://public.example/x.torrent", "torrent", `UPDATE sources SET limits = '{"grabs_per_window":5,"window_seconds":86400}'`, false, "grab_limit"},
		"local link":  {"http://127.0.0.1:1/x.torrent", "torrent", "", false, "unreadable"},
	} {
		w, m := grabWorld(t, tc.link, nil)
		w.exec(t, "UPDATE releases SET protocol = ?", tc.protocol)
		if tc.sql != "" {
			w.exec(t, tc.sql)
		}
		before := hits
		got, err := m.ReleaseFiles(context.Background(), w.relID)
		if err != nil || got.Reason != tc.want || len(got.Files) != 0 || got.Files == nil {
			t.Errorf("%s: got %+v %v, want reason %q", name, got, err, tc.want)
		}
		if (hits > before) != tc.fetch {
			t.Errorf("%s: site reached = %v, want %v", name, hits > before, tc.fetch)
		}
	}
}

func TestReleaseFilesUnknownRelease(t *testing.T) {
	_, m := grabWorld(t, "http://public.example/x.torrent", nil)
	if _, err := m.ReleaseFiles(context.Background(), 99999); err == nil {
		t.Fatal("an unknown release gave a list")
	}
}

// The Source's sign-in cookie is used, as a pick does.
func TestReleaseFilesSendsTheCookie(t *testing.T) {
	cookieSite(t, "ipt.example")
	w, m := grabWorld(t, "http://ipt.example/download.php/1/x.torrent", nil)
	w.exec(t, "UPDATE sources SET url = ?", "http://ipt.example")
	w.exec(t, "UPDATE releases SET protocol = 'torrent'")
	m.SourceHeader = cookieHeader
	got, err := m.ReleaseFiles(context.Background(), w.relID)
	if err != nil || got.Total != 1 || got.Files[0] != (ReleaseFile{"lab.mkv", 1}) {
		t.Fatalf("got %+v %v", got, err)
	}
	_ = domain.System
}
