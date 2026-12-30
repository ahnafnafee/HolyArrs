package health

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/doctor"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// A media server that refused a folder says so on its Links row, without the
// folder: a key for the health feed alone may not read the Library.
func TestLinksSayAFolderWasRefused(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	execSQL(t, s, `INSERT INTO media_servers (created_at, created_by, updated_at, updated_by, name, kind, url, enabled, last_error)
		VALUES ('2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}', 'Silo', 'silo', 'http://silo', 1, ?)`, doctor.FolderLine("/tv/Copper Valley"))
	got, err := (&Engine{Store: s, Version: "test", Outside: func() []outbound.State { return nil }}).Links(context.Background())
	if err != nil || len(got) != 1 || got[0].State != jobs.Failed || got[0].Reason != doctor.Line(doctor.Folder) {
		t.Fatalf("%+v %v", got, err)
	}
}
