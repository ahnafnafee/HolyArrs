package library

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The preview judges a folder by the Pick rules the add asks for, as the add
// does: a manual group whose only folder has other rules of its own is passed
// over for the next group, and the add boxes then keep Automatic.
func TestPlacePreviewFollowsThePickRules(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	fourK, hd := addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{fourK.Path: {free: 900 * gib, size: 1000 * gib, disk: "a"}, hd.Path: {free: 100 * gib, size: 1000 * gib, disk: "b"}}, nil, nil)
	ids := twoPickRules(t, s)
	setFolderRules(t, s, fourK.ID, ids[0])
	group(t, s, "4K disks", 1, StrategyManual, 0, fourK.ID)
	group(t, s, "HD disks", 2, StrategyMostFree, 0, hd.ID)

	h := &FolderHandlers{Store: s, DownloadPaths: func(*http.Request) []string { return nil },
		Actor: func(*http.Request) domain.Actor { return domain.System }, Fail: WriteError}
	m := http.NewServeMux()
	h.Routes(m)
	get := func(q string) (int, PlaceView) {
		rec := httptest.NewRecorder()
		m.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/storage-groups/place?kind=movie"+q, nil))
		var v PlaceView
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return rec.Code, v
	}
	// Other rules: the manual 4K group does not fit, the HD group picks.
	if code, v := get("&pick_rules_id=" + strconv.FormatInt(ids[1], 10)); code != 200 || v.Folder == nil || v.Folder.ID != hd.ID || len(v.Choices) != 0 || v.Group != "HD disks" {
		t.Fatalf("other rules: %d %+v", code, v)
	}
	// Its own rules: the manual group leaves the pick to the person.
	if code, v := get("&pick_rules_id=" + strconv.FormatInt(ids[0], 10)); code != 200 || v.Folder != nil || len(v.Choices) != 1 || v.Choices[0].ID != fourK.ID {
		t.Fatalf("its rules: %d %+v", code, v)
	}
	// The add itself agrees with the preview.
	if lf, _, turn, err := TitleFolder(ctx, s, 0, "movie", ids[1], nil, false, domain.System); err != nil || lf.ID != hd.ID {
		t.Fatalf("add with other rules: got %d err %v", lf.ID, err)
	} else {
		DropTurn(turn)
	}
	if code, _ := get("&pick_rules_id=x"); code != http.StatusBadRequest {
		t.Fatalf("bad rules id: %d", code)
	}
}
