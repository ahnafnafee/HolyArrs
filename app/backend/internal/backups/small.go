package backups

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// dropAnswersMin is how much the kept metadata answers must take before a
// backup leaves them out: less is not worth writing the copy again.
var dropAnswersMin int64 = 16 << 20

// leaveOutAnswers takes the kept metadata answers, which HolyArrs can fetch
// again, out of a copy made for a backup. What goes wrong only leaves the
// backup larger.
func leaveOutAnswers(ctx context.Context, copied string) {
	if metadata.AnswerBytes(ctx, copied) < dropAnswersMin {
		return
	}
	if err := metadata.DropAnswers(ctx, copied); err != nil && ctx.Err() == nil {
		log.Printf("backup: this one may be larger than needed: %v", err)
	}
}

// withoutAnswers is leaveOutAnswers for the main copy an update left, in files
// under its name in the backup. That copy is the way back until its backup is
// made, so it stays as it is and a second one is changed and put in files. When
// there is little to gain, no room or an error, files stays as it is. The
// caller calls the returned function once the backup is made.
func (m *Manager) withoutAnswers(ctx context.Context, files map[string]string) func() {
	raw := files[database.MainFile]
	// Going back by command, with HolyArrs stopped, takes the copy as it is.
	if m.Store == nil || raw == "" || metadata.AnswerBytes(ctx, raw) < dropAnswersMin {
		return func() {}
	}
	// The second copy, the smaller one made from it and the backup.
	if err := m.room(m.Dir, "config", 3*sizeOf(raw)+unpackHeadroom); err != nil {
		log.Printf("backup: this one keeps the metadata cache in it: %v", err)
		return func() {}
	}
	tmp, err := os.MkdirTemp(m.Dir, ".backup-")
	if err != nil {
		return func() {}
	}
	second := filepath.Join(tmp, database.MainFile)
	if err = copyTo(ctx, raw, second); err == nil {
		err = metadata.DropAnswers(ctx, second)
	}
	if err == nil {
		files[database.MainFile] = second
	} else if ctx.Err() == nil {
		log.Printf("backup: this one may be larger than needed: %v", err)
	}
	return func() { _ = os.RemoveAll(tmp) }
}

func copyTo(ctx context.Context, from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = files.CopyData(dst, ctxReader{ctx, src})
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	return err
}
