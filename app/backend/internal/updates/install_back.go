package updates

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// ExitDataTooNew is the dry run's exit code for data newer than it reads.
const ExitDataTooNew = 3

// askTimeout is how long a version may take to say whether it reads the data.
const askTimeout = time.Minute

var errNoCopy = errors.New("this version changed the database and no copy from before it is kept, so going back is not safe")

var tooNewRx = regexp.MustCompile(`(\S+) holds data newer than this version knows \(\d+ > (\d+)\)`)

// Backup is a kept copy of the data from before the update to a version. The
// one without a Name is the launcher's own copy, which the launcher puts back
// itself.
type Backup struct {
	Name string
	To   string
	At   time.Time
}

// DataTooNew says a version cannot read the data because a newer one changed
// it. Main and Events are the newest it does read of the database it refused;
// 0 is no word on that one.
type DataTooNew struct {
	Main, Events int
	says         string
}

func (e *DataTooNew) Error() string { return e.says }

// TooNewLine is what the dry run prints before it exits with ExitDataTooNew.
// Going back reads it from older versions too, so the words stay as they are.
func TooNewLine(file string, have, reads int) string {
	return fmt.Sprintf("%s holds data newer than this version knows (%d > %d)", file, have, reads)
}

// BackNeeds is the backup that has to go back along with the program: nil
// when the version being returned to reads the data as it is. Changes made
// since that backup are left behind, so the owner is asked first.
func (in *Installer) BackNeeds(ctx context.Context) (*Backup, error) {
	if err := in.mayGoBack(); err != nil {
		return nil, err
	}
	if f := in.folder(); copyFor(f) == in.Version {
		fi, err := os.Stat(filepath.Join(f.path(dbCopyFolder), copyForFile))
		if err != nil {
			return nil, err
		}
		return &Backup{At: fi.ModTime().UTC()}, nil
	}
	bin, version := in.backTo()
	if bin == "" || in.BackupFor == nil {
		return nil, nil
	}
	// Not cut short with the request: no answer would read as "it can".
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), askTimeout)
	defer cancel()
	var tooNew *DataTooNew
	err := in.dryRun(ctx, bin, in.ConfigDir)
	// A write at that moment can keep it from reading, so it is asked again.
	for range 2 {
		if err == nil || errors.As(err, &tooNew) {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
		err = in.dryRun(ctx, bin, in.ConfigDir)
	}
	if !errors.As(err, &tooNew) {
		if err != nil {
			// Not a no: a version that misbehaves can still be left.
			log.Printf("updates: could not ask the older version whether it reads the data: %v", err)
		}
		return nil, nil
	}
	old, err := in.BackupFor(tooNew.Main, tooNew.Events)
	if err != nil {
		return nil, err
	}
	if old == nil || !in.undoes(old, version) {
		return nil, errNoCopy
	}
	return old, nil
}

// undoes says old is from before the update being left. Any other is far too
// old: it is from before an update version already had, or from one it was
// already brought back from. Only when the launcher passes over the previous
// download does it leave more than one update, the first to one in between.
func (in *Installer) undoes(old *Backup, version string) bool {
	if old.To == in.Version {
		return true
	}
	var prev Installed
	over := in.folder().read(previousFile, &prev) && prev.Version != "" && prev.Version != version
	return over && Newer(old.To, version)
}

// GoBack leaves the running downloaded version: it goes on the skip list and
// the launcher returns to the previous version (or the image's). With old,
// that backup is put in place for its start first. Unpacking a big one takes
// a while, so that part runs on after GoBack returns and Progress follows it;
// when it fails, the running version stays and nothing changes.
func (in *Installer) GoBack(ctx context.Context, old *Backup) error {
	if err := in.mayGoBack(); err != nil {
		return err
	}
	in.mu.Lock()
	if in.installing {
		defer in.mu.Unlock()
		if in.goingBack {
			return nil // a second click changes nothing
		}
		return errors.New("an update is being installed; try again when it is done")
	}
	in.installing, in.goingBack = true, true
	in.mu.Unlock()
	if old == nil || old.Name == "" {
		if err := in.folder().addSkip(in.Version); err != nil {
			in.back(PhaseFailed, err.Error())
			return err
		}
		in.leave()
		return nil
	}
	in.back(PhaseCopying, "")
	go func() {
		if err := in.putBack(context.WithoutCancel(ctx), old.Name); err != nil {
			log.Printf("updates: staying on %s, %s could not be put back: %v", in.Version, old.Name, err)
			in.back(PhaseFailed, err.Error())
			return
		}
		log.Printf("updates: the data from before the update to %s goes back too (%s)", in.Version, old.Name)
		in.leave()
	}()
	return nil
}

// leave restarts; the launcher goes back, as this version is on the skip list.
func (in *Installer) leave() {
	_ = in.folder().write(goBackFile, Installed{Version: in.Version})
	in.back(PhaseRestarting, "")
	in.announce()
	if in.Restart != nil {
		in.Restart()
	}
}

// putBack puts a backup in place for the next start once the version being
// returned to has read it. This version goes on the skip list first: it must
// never start again on the older data.
func (in *Installer) putBack(ctx context.Context, name string) error {
	f, skipped := in.folder(), false
	err := in.PutBack(name, func(dir string) error {
		ctx, cancel := context.WithTimeout(ctx, askTimeout)
		defer cancel()
		bin, _ := in.backTo()
		if err := in.dryRun(ctx, bin, dir); err != nil {
			log.Printf("updates: the older version cannot read %s: %v", name, err)
			return errors.New("the older version cannot read the data from before the update, so nothing was changed; see the log")
		}
		err := f.addSkip(in.Version)
		skipped = err == nil
		return err
	})
	if err != nil && skipped {
		f.dropSkip(in.Version)
	}
	return err
}

func (in *Installer) mayGoBack() error {
	if os.Getenv(envFromVolume) != "1" {
		return errors.New("this is the image's own version; there is nothing to go back to")
	}
	if !in.canGoBack() {
		return errNoCopy
	}
	return nil
}

// canGoBack is false when going back would reach the image's version on a
// database the running version changed, with no copy to put back.
func (in *Installer) canGoBack() bool {
	f := in.folder()
	var p, cur Installed
	if f.read(previousFile, &p) && p.Version != "" {
		return true
	}
	if !f.read(currentFile, &cur) || cur.Version != in.Version || !cur.Migrates {
		return true
	}
	return copyFor(f) == in.Version
}

// backTo is the program the launcher returns to and its version: the previous
// download when it passes the launcher's own checks, else the image's ("" when
// unknown).
func (in *Installer) backTo() (bin, version string) {
	f := in.folder()
	image := os.Getenv(envImageVersion)
	var prev Installed
	if f.read(previousFile, &prev) && prev.Version != "" && (image == "" || Newer(prev.Version, image)) {
		l := &Launcher{ConfigDir: in.ConfigDir, Keys: in.keys()}
		if l.refuse(f, prev) == "" {
			return prev.Path, prev.Version
		}
	}
	return os.Getenv(envImageBin), image
}

// back sets the current step of going back; a failed one lets go again.
func (in *Installer) back(phase, msg string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if phase == PhaseFailed {
		in.installing, in.goingBack = false, false
	}
	in.prog = Progress{Phase: phase, Version: in.Version, Message: msg, Back: true, At: time.Now().UTC()}
}

func dataTooNew(says string) *DataTooNew {
	e := &DataTooNew{says: says}
	if m := tooNewRx.FindStringSubmatch(says); m != nil {
		reads, _ := strconv.Atoi(m[2])
		switch m[1] {
		case database.MainFile:
			e.Main = reads
		case database.EventsFile:
			e.Events = reads
		}
	}
	return e
}
