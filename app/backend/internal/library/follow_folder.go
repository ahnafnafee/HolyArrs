package library

import (
	"context"
	"log"
	"path"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// FollowFolderAfterImport runs after a download was imported. When its
// title is a movie whose folder pattern holds words from the file (such as
// {quality}) and the folder would now get another name, it queues a rename
// of only that move, so the folder follows an upgrade straight away. It is
// the same rename as Rename files (journal, checks, recovery); with Rename
// on import off, nothing moves.
func (s *Service) FollowFolderAfterImport(ctx context.Context, downloadID int64) {
	if s.Queue == nil {
		return
	}
	var d domain.Download
	if database.Get(ctx, s.Store.Read(), "downloads", downloadID, &d) != nil {
		return
	}
	var titleID int64
	var kind string
	for _, sid := range d.SlotIDs {
		k, err := mediafiles.SlotKind(ctx, s.Store.Read(), sid)
		if err != nil {
			continue
		}
		if titleID, err = mediafiles.SlotTitleID(ctx, s.Store.Read(), sid); err == nil {
			kind = k
			break
		}
	}
	if kind != "movie" {
		return
	}
	ns, err := mediafiles.ReadNaming(ctx, s.Store.Read())
	if err != nil || !ns.RenameOnImport {
		return
	}
	plan, hash, err := PlanRenameHashed(ctx, s.Store.Read(), []int64{titleID})
	if err != nil {
		return
	}
	var files []int64
	for _, st := range plan {
		if st.restyle {
			continue // an own folder name changes only through Rename files
		}
		if st.FolderKept != "" {
			log.Printf("movie folder after import, %s: %s", st.TitleName, st.FolderKept)
		} else if st.Skip != "" {
			log.Printf("movie folder after import, %s: %s stays: %s", st.TitleName, path.Base(st.From), st.Skip)
		}
		if st.Skip == "" && st.To != "" && path.Dir(st.To) != path.Dir(st.From) {
			files = append(files, st.FileID)
		}
	}
	if len(files) == 0 {
		return
	}
	ts, fs := []any{titleID}, []any{}
	for _, id := range files {
		fs = append(fs, id)
	}
	// Its own key: never merged with a Rename files the owner asked for.
	key := "rename_files:folder:" + strconv.FormatInt(titleID, 10)
	if _, _, err := s.Queue.Enqueue(ctx, KindRename, nil, map[string]any{"title_ids": ts, "file_ids": fs, "plan_hash": hash}, key, domain.System); err != nil {
		log.Printf("queue the folder rename after import: %v", err)
	}
}
