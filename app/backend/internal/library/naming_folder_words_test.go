package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A movie folder pattern with file words saves (#1254): the folder is filled
// in at import and renamed after it.
func TestPutNamingAcceptsFileWordsInFolderPattern(t *testing.T) {
	s := open(t)
	h := &OrganiseHandlers{OrganiseDeps{Store: s}}
	pat := "{title} ({year}) {edition} {quality} {group} {video_codec}"
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings/naming", strings.NewReader(`{"folder_pattern":"`+pat+`"}`))
	rec := httptest.NewRecorder()
	h.putNaming(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	ns, err := mediafiles.ReadNaming(context.Background(), s.Read())
	if err != nil || ns.FolderPattern != pat {
		t.Fatalf("saved %q, %v", ns.FolderPattern, err)
	}
}

// The Settings preview fills file words into the folder example too, so a
// pattern like chesh's shows what the folder becomes after import (#1254).
func TestNamingExampleFolderFillsFileWords(t *testing.T) {
	ns := mediafiles.NamingDefaults()
	ns.FolderPattern = "{title} ({year}) {edition} {quality} {group} {video_codec}"
	_, folder := namingExamples(ns)
	for _, w := range []string{"IMAX", "1080p", "HOLYARRS", "x264"} {
		if !strings.Contains(folder, w) {
			t.Errorf("folder example %q misses %s", folder, w)
		}
	}
	ns.FolderPattern = "{title} ({year})"
	if _, folder = namingExamples(ns); folder != "Dune - Part Two (2024)" {
		t.Errorf("plain folder example %q", folder)
	}
}
