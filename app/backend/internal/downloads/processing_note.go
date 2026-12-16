package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
)

// processingNoteMax keeps a plugin's reason to one short line of the row.
const processingNoteMax = 60

// processingDownloads lists the downloads whose import waits for a plugin,
// each with the reason the plugin gave, which may be empty.
func processingDownloads(ctx context.Context, db *sql.DB) map[int64]string {
	results, err := jobs.LiveResults(ctx, db, "import_download")
	if err != nil {
		log.Printf("downloads: reading the imports a plugin holds: %v", err)
		return nil
	}
	out := map[int64]string{}
	for id, raw := range results {
		var kept struct {
			On     []string `json:"waiting_on"`
			Reason string   `json:"waiting_reason"`
		}
		if json.Unmarshal(raw, &kept) != nil || len(kept.On) == 0 {
			continue
		}
		note := []rune(strings.Join(strings.Fields(kept.Reason), " "))
		if len(note) > processingNoteMax {
			note = append(note[:processingNoteMax-1], '…')
		}
		out[id] = string(note)
	}
	return out
}
