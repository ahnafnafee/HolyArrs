package discover

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TestBrowseTabFor: Browse never shows a part hidden from the person
// (#1346): its tab is gone and "all" narrows to the part they still have.
func TestBrowseTabFor(t *testing.T) {
	for _, c := range []struct {
		hidden  []string
		sw, out string
		ok      bool
	}{
		{nil, "all", "all", true},
		{[]string{"music"}, "all", "all", true},
		{[]string{"movies"}, "all", "shows", true},
		{[]string{"movies"}, "movies", "", false},
		{[]string{"movies"}, "shows", "shows", true},
		{[]string{"shows"}, "all", "movies", true},
		{[]string{"shows"}, "shows", "", false},
		{[]string{"movies", "shows"}, "all", "", false},
	} {
		got, ok := browseTabFor(metadata.View{Hidden: c.hidden}, c.sw)
		if got != c.out || ok != c.ok {
			t.Errorf("hidden %v tab %q: got %q %v, want %q %v", c.hidden, c.sw, got, ok, c.out, c.ok)
		}
	}
}
