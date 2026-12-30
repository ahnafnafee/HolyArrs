package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A disc image is only marked as one: its content is not read, not even
// when it looks like a video inside.
func TestInspectFactsLeavesADiscImageClosed(t *testing.T) {
	f := InspectFacts(mkvFile(t, "Film.ISO", "eng"), "")
	if f[mediafiles.DiscImageKey] != true || f["inspection_status"] != "unsupported" || f["video_codec"] != "" || f["inspection_size"] == nil {
		t.Fatalf("image: %v", f)
	}
	if f := InspectFacts(mkvFile(t, "Film.mkv", "eng"), ""); f[mediafiles.DiscImageKey] != nil || f["inspection_status"] != "complete" {
		t.Fatalf("video: %v", f)
	}
}
