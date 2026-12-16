package downloads

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A download whose import waits for a plugin says so, with a short form of
// the plugin's reason, and stops saying it once the import is under way.
func TestDownloadsViewShowsAPluginAtWork(t *testing.T) {
	t.Parallel()
	x := seed41(t, mediafiles.SlotDownloading, "finished")
	if r := ownRow(t, x); r.Processing {
		t.Fatalf("no plugin: %+v", r)
	}
	exec41(t, x.s, `INSERT INTO jobs (created_at, created_by, updated_at, updated_by, kind, subject, run_after, asked_by, result)
		VALUES ('2026-01-01T00:00:00Z', 'system', '2026-01-01T00:00:00Z', 'system', 'import_download',
		json_object('type', 'download', 'id', ?), '2026-01-01T00:00:00Z', 'system', json_object('waiting_on', json_array('enc'), 'waiting_reason', ?))`,
		x.dlID, "encoding,\n40% "+strings.Repeat("x", 100))
	r := ownRow(t, x)
	if !r.Processing || !strings.HasPrefix(r.ProcessingNote, "encoding, 40% x") || len([]rune(r.ProcessingNote)) != processingNoteMax {
		t.Fatalf("at work: %v %q", r.Processing, r.ProcessingNote)
	}
	exec41(t, x.s, `UPDATE slots SET state = 'importing'`)
	if r := ownRow(t, x); r.Processing || r.Phase != "importing" {
		t.Fatalf("importing: %q %v", r.Phase, r.Processing)
	}
	exec41(t, x.s, `UPDATE slots SET state = 'downloading'`)
	exec41(t, x.s, `UPDATE jobs SET state = 'done' WHERE kind = 'import_download'`)
	if r := ownRow(t, x); r.Processing {
		t.Fatal("a finished job holds nothing")
	}
}
