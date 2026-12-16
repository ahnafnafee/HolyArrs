package discover

import (
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// A viewer in another language sees the user's own title; the
// synopsis is still translated.
func TestOwnTitleShownInEveryLanguage(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/titles/1", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	v := TitleView{Kind: "show", Name: "Dom z papieru", CustomName: true, Overview: strPtr("English story")}
	FillTitleView(r, spanishText{metadata.Lab()}, &v, "8")
	if v.Name != "Dom z papieru" || v.Overview == nil || *v.Overview != "Historia 8" {
		t.Fatalf("view %+v", v)
	}
}
