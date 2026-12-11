package health

import (
	"maps"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// Only the no-hardlink warning names its folder, so only that row gets the
// "Copying is expected" button.
func TestSettingsStatusNamesHardlinkWarnings(t *testing.T) {
	a := SettingsStatus(StatusInput{Checks: []domain.HealthCheck{
		{Key: "library_folder:3", Kind: "library_folder", Subject: "/media/tv", State: Warning, Message: "copied"},
		{Key: "library_folder:4", Kind: "library_folder", Subject: "/media/ro", State: Error, Message: "cannot write"},
		{Key: "disk_space:3", Kind: "disk_space", Subject: "/media/tv", State: Warning, Message: "low"},
		{Key: "library_folder:5", Kind: "library_folder", Subject: "/media/ok", State: OK},
	}})
	if want := map[string]int64{"/media/tv: copied": 3}; !maps.Equal(a.NoHardlink, want) {
		t.Fatalf("NoHardlink = %v, want %v", a.NoHardlink, want)
	}
}
