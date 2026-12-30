package mediaservers

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// leave gathers a folder a title went away from. Whether the folder itself is
// gone is looked up when the batch is sent: other titles or files can still be
// in it, and a rename clears it only after the last file. What was gathered
// for the folder is kept apart, so a neighbour's import is not lost.
func (l *Linker) leave(ctx context.Context, folder, kind string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.kinds == nil {
		l.kinds = map[string]string{}
	}
	if l.left == nil {
		l.left = map[string]bool{}
	}
	if kind != "" {
		l.kinds[folder] = kind
	}
	l.left[folder] = false
	l.flushLater(ctx)
}

// flushLater sends the batch after Delay. The caller holds l.mu.
func (l *Linker) flushLater(ctx context.Context) {
	if l.timer != nil {
		return
	}
	d := l.Delay
	if d <= 0 {
		d = 10 * time.Second
	}
	l.wg.Add(1)
	l.timer = time.AfterFunc(d, func() {
		defer l.wg.Done()
		jobs.Guard("media_servers", func() { l.Flush(context.WithoutCancel(ctx)) })
	})
}

// lookAtLeft notes which folders that titles left are still on disk, marks the
// Library folder roots among them in roots, and adds those the batch does not
// name yet to folders. Only a folder that is surely gone counts as gone: a
// share that does not answer well says nothing about the titles still in it.
func (l *Linker) lookAtLeft(ctx context.Context, folders []string, batch map[string]string, left, roots map[string]bool) []string {
	if len(left) == 0 {
		return folders
	}
	all := mediafiles.LibraryRoots(ctx, l.Store.Read())
	for f := range left {
		_, err := os.Stat(f)
		left[f] = !errors.Is(err, fs.ErrNotExist)
		if all[f] {
			roots[f] = true
		}
		if _, ok := batch[f]; !ok {
			folders = append(folders, f)
		}
	}
	return folders
}

// importedToo is an import with another change on top. It is sent as changed,
// and a server that only wants imports still hears of it.
const importedToo = "imported too"

// piledUp is the change of a folder in which two different ones came together.
func piledUp(a, b string) string {
	for _, ch := range []string{a, b} {
		if ch == Created || ch == importedToo {
			return importedToo
		}
	}
	return Modified
}

// leftChange is what a server hears of a folder a title left, "" for nothing.
// Gone, it is a delete, whatever happened in it before: Silo refuses to scan a
// folder that is gone. Still there, it changed: a server that wants deletes
// drops the title that left, one that wants the other change (was) gets it.
func leftChange(m domain.MediaServer, was string, there bool) string {
	switch {
	case !there && m.OnDelete:
		return Deleted
	case there && (m.OnDelete || wants(m, was)):
		return Modified
	}
	return ""
}

// wants says whether the server's switches let a gathered change through.
func wants(m domain.MediaServer, change string) bool {
	switch change {
	case Created, subtitleWritten:
		return m.OnImport
	case importedToo:
		return m.OnImport || m.OnRename
	case Modified:
		return m.OnRename
	case Deleted:
		return m.OnDelete
	}
	return false
}

// CatchUp gathers the renames and moves stored since from, before Watch
// listened: the ones a stop cut off, finished at the start of the app.
func (l *Linker) CatchUp(ctx context.Context, from time.Time) {
	f := database.EventFilter{Kinds: []string{domain.EventRenamed, domain.EventTitleMoved}, From: from, Limit: 500}
	for {
		es, _, err := l.Store.Events(ctx, f)
		if err != nil {
			log.Printf("media servers: %v", err)
			return
		}
		for _, e := range es {
			l.see(ctx, e)
		}
		if len(es) < f.Limit {
			return
		}
		f.Offset += f.Limit
	}
}
