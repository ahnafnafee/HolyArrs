package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// route: POST /api/v1/titles/delete
// route: POST /api/v1/titles/relink/suggest
// route: POST /api/v1/titles/relink
func TestLibraryBulkRoutes(t *testing.T) {
	t.Parallel()
	url, _, lib, id, _ := organiseWorld(t)
	do(t, "POST", url+"/api/v1/titles/delete", `{"ids":[]}`, 400)
	do(t, "POST", url+"/api/v1/titles/relink/suggest", `{"ids":[]}`, 400)
	do(t, "POST", url+"/api/v1/titles/relink", `{"links":[{"title_id":1}]}`, 400)
	var none struct {
		Copies []any `json:"copies"`
		Fine   int   `json:"fine"`
	}
	_ = json.Unmarshal(do(t, "POST", url+"/api/v1/titles/relink/suggest", `{"ids":[`+itoa(id)+`]}`, 200), &none)
	if len(none.Copies) != 0 || none.Fine != 1 {
		t.Fatalf("nothing missing: %+v", none)
	}
	var p struct {
		Files   int   `json:"files"`
		Bytes   int64 `json:"bytes"`
		Applied int   `json:"applied"`
	}
	_ = json.Unmarshal(do(t, "POST", url+"/api/v1/titles/delete", `{"ids":[`+itoa(id)+`],"delete_files":true}`, 200), &p)
	if p.Files != 1 || p.Applied != 0 {
		t.Fatalf("preview %+v", p)
	}
	do(t, "GET", url+"/api/v1/titles/"+itoa(id), "", 200) // a preview leaves the title
	_ = json.Unmarshal(do(t, "POST", url+"/api/v1/titles/delete", `{"ids":[`+itoa(id)+`],"delete_files":true,"apply":true}`, 200), &p)
	if p.Files != 1 || p.Applied != 1 {
		t.Fatalf("apply %+v", p)
	}
	held := false
	_ = filepath.WalkDir(lib, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(filepath.ToSlash(path), "/"+importer.HoldingDir+"/") {
			held = true
		}
		return nil
	})
	if !held {
		t.Error("no file went to the holding folder")
	}
}
