package discover

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/requests"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// titleBatch holds the movie Slots (with their Downloads and Files) and the
// asks of every Title, read in a few queries, so listing all Titles does
// not query them once per Title.
type titleBatch struct {
	slots     map[int64][]mediafiles.Slot // by title id (movies only)
	downloads map[int64]domain.Download
	files     map[int64]mediafiles.File
	labels    map[int64]mediafiles.Version
	asks      map[int64][]requests.View
}

type titleBatchKey struct{}

func batchOf(ctx context.Context) *titleBatch {
	b, _ := ctx.Value(titleBatchKey{}).(*titleBatch)
	return b
}

// WithTitleBatch reads the batch for the selected Titles and keeps it on ctx for View.
func (h *ViewHandlers) WithTitleBatch(ctx context.Context, selection mediafiles.TitleSelection) (context.Context, error) {
	return h.withTitleBatch(ctx, selection, false)
}

// WithTitleBatchGrid reads the same batch as WithTitleBatch, but projects only
// the File columns the Library grid keeps (id, state, quality) so large
// media_info JSON blobs are not read or decoded for every movie.
func (h *ViewHandlers) WithTitleBatchGrid(ctx context.Context, selection mediafiles.TitleSelection) (context.Context, error) {
	return h.withTitleBatch(ctx, selection, true)
}

func (h *ViewHandlers) withTitleBatch(ctx context.Context, selection mediafiles.TitleSelection, grid bool) (context.Context, error) {
	db := h.Store.Reader(ctx)
	b := &titleBatch{slots: map[int64][]mediafiles.Slot{}, downloads: map[int64]domain.Download{}, files: map[int64]mediafiles.File{},
		labels: map[int64]mediafiles.Version{}, asks: map[int64][]requests.View{}}
	movieItems := " FROM items i JOIN titles t ON t.id = i.title_id WHERE t.kind = 'movie'" + selection.And("t.id")
	args := selection.Args()
	var err error
	if selection.Holds("movie") {
		// Scan only the Slot columns View uses instead of decoding every column
		// and JSON actor field via reflection for tens of thousands of slots.
		slotRows, err := db.QueryContext(ctx, `SELECT i.title_id, s.id, s.item_id, s.version_id, s.state, s.active_download_id, s.file_id, s.last_reason, s.chosen_release_id, s.updated_at
			FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
			WHERE t.kind = 'movie'`+selection.And("t.id")+` ORDER BY s.id`, args...)
		if err != nil {
			return ctx, err
		}
		hasActiveDL := false
		hasFiles := false
		for slotRows.Next() {
			var titleID int64
			var s mediafiles.Slot
			var activeDL, fileID, chosenRel sql.NullInt64
			var lastReason sql.NullString
			var updatedAt string
			if err := slotRows.Scan(&titleID, &s.ID, &s.ItemID, &s.VersionID, &s.State, &activeDL, &fileID, &lastReason, &chosenRel, &updatedAt); err != nil {
				slotRows.Close()
				return ctx, err
			}
			if activeDL.Valid {
				v := activeDL.Int64
				s.ActiveDownloadID = &v
				hasActiveDL = true
			}
			if fileID.Valid {
				v := fileID.Int64
				s.FileID = &v
				hasFiles = true
			}
			if lastReason.Valid {
				v := lastReason.String
				s.LastReason = &v
			}
			if chosenRel.Valid {
				v := chosenRel.Int64
				s.ChosenReleaseID = &v
			}
			// RFC3339Nano, like the shared row reader: it also takes times written
			// with fewer fraction digits (SQL strftime), so a stuck pick still shows.
			if t, err := time.Parse(time.RFC3339Nano, updatedAt); err == nil {
				s.UpdatedAt = t
			}
			b.slots[titleID] = append(b.slots[titleID], s)
		}
		if err := slotRows.Err(); err != nil {
			slotRows.Close()
			return ctx, err
		}
		slotRows.Close()

		movieSlots := "item_id IN (SELECT i.id" + movieItems + ")"
		if hasActiveDL {
			ds, err := database.Select[domain.Download](ctx, db, "downloads", "id IN (SELECT active_download_id FROM slots WHERE "+movieSlots+")", args...)
			if err != nil {
				return ctx, err
			}
			for _, d := range ds {
				b.downloads[d.ID] = d
			}
		}
		if hasFiles {
			if grid {
				fileRows, err := db.QueryContext(ctx, `SELECT f.id, f.state, f.quality,
					CASE WHEN json_valid(f.media_info) THEN json_extract(f.media_info, '$.runtime_seconds') END
					FROM files f WHERE f.id IN (SELECT s.file_id FROM slots s JOIN items i ON i.id = s.item_id JOIN titles t ON t.id = i.title_id
						WHERE t.kind = 'movie'`+selection.And("t.id")+` AND s.file_id IS NOT NULL)`, args...)
				if err != nil {
					return ctx, err
				}
				for fileRows.Next() {
					var f mediafiles.File
					var qRaw string
					var runtime any // for the play-length mark (#1968)
					if err := fileRows.Scan(&f.ID, &f.State, &qRaw, &runtime); err != nil {
						fileRows.Close()
						return ctx, err
					}
					if qRaw != "" {
						_ = json.Unmarshal([]byte(qRaw), &f.Quality)
					}
					f.MediaInfo = map[string]any{"runtime_seconds": runtime}
					b.files[f.ID] = f
				}
				if err := fileRows.Err(); err != nil {
					fileRows.Close()
					return ctx, err
				}
				fileRows.Close()
			} else {
				fs, err := database.Select[mediafiles.File](ctx, db, "files", "id IN (SELECT file_id FROM slots WHERE "+movieSlots+")", args...)
				if err != nil {
					return ctx, err
				}
				for _, f := range fs {
					b.files[f.ID] = f
				}
			}
		}
		// Reuse versions already loaded by WithTitleFacts when present so we do
		// not query and decode every movie Version a second time.
		if f := factsOf(ctx); f != nil {
			for _, vs := range f.versions {
				for _, v := range vs {
					b.labels[v.ID] = v
				}
			}
		} else {
			vs, err := database.Select[mediafiles.Version](ctx, db, "versions", "title_id IN (SELECT id FROM titles WHERE kind = 'movie')"+selection.And("title_id"), args...)
			if err != nil {
				return ctx, err
			}
			for _, v := range vs {
				b.labels[v.ID] = v
			}
		}
	}
	// Asks: the same rules as titleAsks, in one read.
	who, ok := webserver.From(ctx)
	where := "a.title_id IS NOT NULL" + selection.And("a.title_id")
	var views []requests.View
	if !ok || who.Has(webserver.PermApprove) {
		views, err = h.Asks.Views(ctx, where, args...)
	} else {
		views, err = h.Asks.Views(ctx, where+" AND EXISTS (SELECT 1 FROM ask_people p WHERE p.ask_id = a.id AND p.user_id = ?)", append(args, who.UserID)...)
		for i := range views {
			views[i].Mine = true
		}
		requests.HideDeciderNames(views)
	}
	if err != nil {
		return ctx, err
	}
	for _, v := range views {
		if v.TitleID != nil {
			b.asks[*v.TitleID] = append(b.asks[*v.TitleID], v)
		}
	}
	return context.WithValue(ctx, titleBatchKey{}, b), nil
}

type showBatchKey struct{}

func showBatchOf(ctx context.Context) map[int64]*shows.Info {
	m, _ := ctx.Value(showBatchKey{}).(map[int64]*shows.Info)
	return m
}

// WithShowBatch reads show summaries for every show in ts in a fixed number of
// queries and keeps them on ctx so View avoids per-show queries.
func WithShowBatch(ctx context.Context, db database.Lister, ts []mediafiles.Title) (context.Context, error) {
	var showTitles []mediafiles.Title
	for _, t := range ts {
		if t.Kind == "show" {
			showTitles = append(showTitles, t)
		}
	}
	if len(showTitles) == 0 {
		return ctx, nil
	}
	infos, err := shows.InfosOf(ctx, db, showTitles)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, showBatchKey{}, infos), nil
}

// asksFor answers a Title's asks from the batch (never nil, as Views).
func (b *titleBatch) asksFor(id int64) []requests.View {
	if v := b.asks[id]; v != nil {
		return v
	}
	return []requests.View{}
}
