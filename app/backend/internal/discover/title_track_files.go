package discover

import (
	"context"
	"database/sql"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/shows"
)

// FolderOf names the folder plugin was given that holds file (a real path)
// and the path inside it; ok is false when none does (plugins.Engine.FolderOf).
type FolderOf func(plugin, file string) (name, rel string, ok bool)

// AddPluginFiles tells a plugin where it finds the file of each track or
// episode Slot: PluginFile (folder and path, as for the subtitle hook) and
// File without its Library path (size, quality, languages). Only for a plugin
// caller and only for files inside a folder the owner gave it; links out of
// that folder don't count. Everyone else's Slots stay as they were.
func AddPluginFiles(ctx context.Context, db *sql.DB, slots map[int64][]shows.EpisodeSlot, folderOf FolderOf) {
	who, ok := webserver.From(ctx)
	if !ok || who.Via != "plugin" || who.PluginID == "" || folderOf == nil {
		return
	}
	var ids []int64
	for _, sl := range slots {
		for _, s := range sl {
			if s.FileID != nil {
				ids = append(ids, *s.FileID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	type found struct {
		file mediafiles.File
		pf   *shows.PluginFile
	}
	got := map[int64]found{}
	fs, roots, err := mediafiles.PresentFilesWithRoots(ctx, db, ids)
	if err != nil {
		return
	}
	for _, f := range fs {
		root, ok := roots[f.VersionID]
		if !ok {
			continue
		}
		real, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(f.RelativePath)))
		if err != nil {
			continue // gone from disk, or a broken link
		}
		if name, rel, ok := folderOf(who.PluginID, real); ok {
			got[f.ID] = found{f, &shows.PluginFile{Folder: name, Path: rel}}
		}
	}
	for _, sl := range slots {
		for i := range sl {
			if sl[i].FileID == nil {
				continue
			}
			if g, ok := got[*sl[i].FileID]; ok {
				sl[i].PluginFile = g.pf
				if sl[i].File == nil {
					sl[i].File = TrimFile(&g.file)
				}
			}
		}
	}
}
