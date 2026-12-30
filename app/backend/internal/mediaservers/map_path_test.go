package mediaservers

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func TestMapPathLongestFolder(t *testing.T) {
	m := domain.MediaServer{PathFrom: "/tv/", PathTo: "/shows", ExtraPathMappings: []domain.MediaServerPath{
		{PathFrom: "/tv/kids", PathTo: "smb://nas/kids/"},
		{PathFrom: "/shows", PathTo: "/elsewhere"},
		{PathFrom: `D:\TV`, PathTo: "/shows"},
		{PathFrom: `\\NAS\Movies`, PathTo: `M:\`},
	}}
	for _, tc := range []struct{ path, want string }{
		{"/tv", "/shows"},
		{"/tv/kids", "smb://nas/kids"},
		{"/tv/kids/Show", "smb://nas/kids/Show"},
		{"/tv/kids-old/Show", "/shows/kids-old/Show"},
		{"/tv-old/Show", "/tv-old/Show"},
		{"/TV/Show", "/TV/Show"},
		{`d:\tv\Show/Episode`, "/shows/Show/Episode"},
		{`\\nas\movies/Film`, `M:\Film`},
	} {
		if got := MapPath(m, tc.path); got != tc.want {
			t.Errorf("%q mapped to %q, want %q", tc.path, got, tc.want)
		}
	}
	m.PathFrom, m.PathTo = "/tv/kids", "/kids"
	m.ExtraPathMappings = []domain.MediaServerPath{{PathFrom: "/tv", PathTo: "/shows"}, {PathFrom: "/", PathTo: "/all"}}
	if got := MapPath(m, "/tv/kids/Show"); got != "/kids/Show" {
		t.Fatal(got)
	}
	if got := MapPath(m, "/film"); got != "/all/film" {
		t.Fatal(got)
	}
	m = domain.MediaServer{PathFrom: "/data/media", PathTo: "/"}
	if got := MapPath(m, "/data/media/tv/Show"); got != "/tv/Show" {
		t.Fatal(got)
	}
}

// The config file compares how a server reads with how it read after the last
// save. A new field in every answer makes the first start after an update send
// the file's key again, over one changed only in the app.
func TestServerWithOnePairReadsAsBefore(t *testing.T) {
	b, err := json.Marshal(ViewOf(domain.MediaServer{PathFrom: "/tv", PathTo: "/shows", ExtraPathMappings: []domain.MediaServerPath{}}))
	if err != nil || strings.Contains(string(b), "extra_path_mappings") {
		t.Fatalf("%s %v", b, err)
	}
}

func TestMediaServerPathEdits(t *testing.T) {
	w := newWorld(t)
	h := ownerMux(&Handlers{Store: w.s, Vault: w.v, Linker: &Linker{Store: w.s, Vault: w.v}})
	send := func(method, body string, status int) View {
		t.Helper()
		path := "/api/v1/media-servers"
		if method == "PUT" {
			path += "/1"
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s %s: got %d %s", method, body, rec.Code, rec.Body)
		}
		var v View
		if status < 400 {
			if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			if v.Token != secrets.Masked {
				t.Fatalf("invalid view %+v", v)
			}
		}
		return v
	}
	v := send("POST", `{"name":"Home","kind":"silo","url":"http://silo","token":"key","path_from":"/tv","path_to":"/shows","extra_path_mappings":[{"path_from":" /movies ","path_to":" /films "},{"path_from":"/TV","path_to":"/other"}]}`, 201)
	want := []domain.MediaServerPath{{PathFrom: "/movies", PathTo: "/films"}, {PathFrom: "/TV", PathTo: "/other"}}
	if !slices.Equal(v.ExtraPathMappings, want) {
		t.Fatalf("created %+v", v)
	}
	send("PUT", `{"name":"Home","path_from":"/new","path_to":"/shows"}`, 200)
	v = send("PUT", `{"name":"Home","on_delete":false}`, 200)
	if v.PathFrom != "/new" || v.OnDelete || !slices.Equal(v.ExtraPathMappings, want) {
		t.Fatalf("edited %+v", v)
	}
	v = send("PUT", `{"name":"Home","extra_path_mappings":null}`, 200) // a blank list in a config file
	if v.PathFrom != "/new" || !slices.Equal(v.ExtraPathMappings, want) {
		t.Fatalf("null extras %+v", v)
	}
	before := mustGet(t, w, 1)
	if err := setPathMappings(&before, Input{pathPairSet: true}); err != ErrFirstPath {
		t.Fatalf("clearing the first pair with additional rows: %v", err)
	}
	for _, fields := range []string{
		`"path_from":"/movies/","path_to":"/other"`,
		`"path_from":"","path_to":""`,
		`"path_from":null,"path_to":null`,
		`"path_from":"/tv"`,
		`"extra_path_mappings":[{}]`,
		`"extra_path_mappings":[{"path_from":"/x","path_to":" "}]`,
		`"extra_path_mappings":[{"path_from":"D:\\TV","path_to":"/a"},{"path_from":"d:\\tv/","path_to":"/b"}]`,
		`"extra_path_mappings":[{"path_from":"\\\\NAS\\TV","path_to":"/a"},{"path_from":"\\\\nas\\tv","path_to":"/b"}]`,
	} {
		send("PUT", `{"name":"Changed","token":"changed",`+fields+`}`, 400)
	}
	got := mustGet(t, w, 1)
	if got.Name != "Home" || *got.TokenSecretID != *before.TokenSecretID || got.PathFrom != "/new" || !slices.Equal(got.ExtraPathMappings, want) {
		t.Fatalf("failed edit changed server %+v", got)
	}
	v = send("PUT", `{"name":"Home","extra_path_mappings":[{"path_from":"/docs","path_to":"/shows"}]}`, 200)
	if v.PathFrom != "/new" || len(v.ExtraPathMappings) != 1 || v.ExtraPathMappings[0].PathFrom != "/docs" {
		t.Fatalf("replacement %+v", v)
	}
	v = send("PUT", `{"name":"Home","extra_path_mappings":[]}`, 200)
	if len(v.ExtraPathMappings) != 0 || v.PathFrom != "/new" {
		t.Fatalf("clear extras %+v", v)
	}
	// A blank line in a config file arrives as null.
	for _, empty := range []string{`""`, "null"} {
		send("PUT", `{"name":"Home","path_from":"/new","path_to":"/shows"}`, 200)
		send("PUT", `{"name":"Home","path_from":`+empty+`,"path_to":`+empty+`}`, 200)
		if m := mustGet(t, w, 1); m.PathFrom != "" || m.PathTo != "" || len(m.ExtraPathMappings) != 0 {
			t.Fatalf("clear with %s: %+v", empty, m)
		}
	}
}
