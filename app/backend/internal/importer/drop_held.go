package importer

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// GoneDir is where a held row's path moves once its file left the disk, so
// nothing counts or lists it as held again.
const GoneDir = HoldingDir + "-gone"

// DeletesAtOnce reports whether the owner chose to skip the holding folder.
func DeletesAtOnce(ctx context.Context, db database.Lister) bool {
	r, err := ReadFileRules(ctx, db)
	return err == nil && r.DeleteAtOnce
}

// WasAt reads from a replaced File's recorded path where it was in its
// Library folder, and whether it waits in the holding folder.
func WasAt(rel string, fileID int64) (was string, held bool) {
	mark := strconv.FormatInt(fileID, 10)
	if in, ok := strings.CutPrefix(rel, GoneDir+"/"); ok {
		rel = strings.TrimSuffix(in, "~"+mark)
	} else if rel, held = strings.CutPrefix(rel, HoldingDir+"/"); !held {
		return strings.TrimSuffix(rel, "#replaced-"+mark), false
	}
	_, rel, _ = strings.Cut(rel, "/") // the day it was set aside
	// holdPath adds ".1" to a name already taken there.
	if ext := path.Ext(rel); ext != "" {
		if _, err := strconv.Atoi(ext[1:]); err == nil && path.Ext(strings.TrimSuffix(rel, ext)) != "" {
			rel = strings.TrimSuffix(rel, ext)
		}
	}
	return rel, held
}

// dropReplaced deletes an upgrade's old copy at once when the owner chose
// that, and then says so in the Event, which names no holding path (as the old
// apps name none without a recycle bin).
func dropReplaced(ctx context.Context, s *database.Store, fileID int64, data map[string]any, by domain.Actor) {
	if DeletesAtOnce(ctx, s.Read()) && DropHeld(ctx, s, fileID, nil, by) {
		data["moved_to"], data["deleted"] = "", true
	}
}

// noteAside records what became of the copy an import by hand set aside.
func (im *Importer) noteAside(ctx context.Context, titleID, fileID int64, from, to string, deleted bool, by domain.Actor) {
	path := filepath.Base(from)
	e := &domain.Event{Actor: by, Kind: domain.EventFileHeld, TitleID: &titleID, Summary: "Moved " + path + " to the holding folder",
		Data: map[string]any{"file_id": fileID, "from": from, "to": to}, GroupKey: "title:" + strconv.FormatInt(titleID, 10)}
	if deleted {
		e.Summary, e.Data["deleted"] = "Deleted "+path+" for good", true
	}
	if im.Store.AddEvent(ctx, e) == nil {
		im.publish("event", e)
	}
}

// DropHeld removes a File just moved to the holding folder, and the
// subtitles held with it, for good. Call it only when the owner deletes at
// once and the move is recorded. It reports whether the File is gone; one it
// cannot remove stays in Recently deleted.
func DropHeld(ctx context.Context, s *database.Store, fileID int64, subs []string, by domain.Actor) bool {
	root, rel, err := mediafiles.UnprotectedHeld(ctx, s.Read(), fileID)
	if err != nil {
		return false
	}
	held, ok := strings.CutPrefix(rel, HoldingDir+"/")
	day, _, deeper := strings.Cut(held, "/")
	if !ok || !deeper {
		return false
	}
	stop := filepath.Join(root, HoldingDir, day)
	// A link goes as the link; the file it points at stays.
	remove := func(p string) bool {
		full := filepath.Join(root, filepath.FromSlash(p))
		if !strings.HasPrefix(p, HoldingDir+"/"+day+"/") || !filepath.IsLocal(filepath.FromSlash(p)) || !insideReal(stop, filepath.Dir(full)) {
			return false
		}
		if fi, err := os.Lstat(full); err != nil || fi.IsDir() {
			return false
		}
		if err := os.Remove(full); err != nil {
			log.Printf("importer: deleting %s for good: %v", p, err)
			return false
		}
		for d := filepath.Dir(full); under(filepath.Join(root, HoldingDir), d) && os.Remove(d) == nil; d = filepath.Dir(d) {
		}
		return true
	}
	if !remove(rel) {
		return false
	}
	for _, sub := range subs {
		remove(sub)
	}
	gone := GoneDir + "/" + held + "~" + strconv.FormatInt(fileID, 10)
	if err := s.Write(ctx, func(tx *sql.Tx) error { return mediafiles.MarkFileGoneTx(tx, fileID, gone, time.Now(), by) }); err != nil {
		log.Printf("importer: noting %s as deleted: %v", rel, err)
	}
	return true
}
