package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestCalendarLibraryEmptyFlag(t *testing.T) {
	t.Parallel()
	s := homeStore(t)
	ctx := context.Background()
	h := &Handlers{
		Deps: Deps{
			Store:       s,
			KidMax:      func(*http.Request) metadata.View { return metadata.View{} },
			PartOn:      func(parts.Part) bool { return false },
			ReadCardArt: func(context.Context, [][2]string, string) map[string]CardArtRow { return nil },
		},
	}

	get := func() (bool, int) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.calendar(rec, httptest.NewRequest("GET", "/api/v1/calendar?from=2026-12-01&to=2026-12-31", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Dates        []any `json:"dates"`
			LibraryEmpty bool  `json:"library_empty"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.LibraryEmpty, len(out.Dates)
	}

	if empty, n := get(); !empty || n != 0 {
		t.Fatalf("empty DB: library_empty=%v dates=%d, want true, 0", empty, n)
	}

	err := s.Write(ctx, func(tx *sql.Tx) error {
		ti := mediafiles.Title{Kind: "movie", Name: "Removed", SortName: "Removed", MetadataSource: "tmdb", WhyAdded: "by_hand", State: "removed", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}
		_, txErr := database.Insert(tx, "titles", &ti, domain.System)
		return txErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if empty, n := get(); !empty || n != 0 {
		t.Fatalf("removed title only: library_empty=%v dates=%d, want true, 0", empty, n)
	}

	err = s.Write(ctx, func(tx *sql.Tx) error {
		ti := mediafiles.Title{Kind: "movie", Name: "Old", SortName: "Old", MetadataSource: "tmdb", WhyAdded: "by_hand", State: "active", NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none", Status: "released"}
		_, txErr := database.Insert(tx, "titles", &ti, domain.System)
		return txErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if empty, n := get(); empty || n != 0 {
		t.Fatalf("active title outside range: library_empty=%v dates=%d, want false, 0", empty, n)
	}
}
