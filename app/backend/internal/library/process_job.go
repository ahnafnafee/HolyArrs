package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/startup"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// KindProcess is the Job that has a plugin change one new file after import,
// then checks the result and swaps it in.
const KindProcess = "process_file"

// The History kinds of a change after import.
const (
	EventProcessed     = "file_processed"
	EventProcessFailed = "file_process_failed"
)

// A plugin that is not running (stopped, restarting, or HolyArrs just
// started), or a disk without room for the copy, is tried again as a new
// Job: after a minute, then twice as long each time up to half an hour,
// for a day (about 55 tries, not 1,440).
var (
	processRetryEvery = time.Minute
	processRetryMax   = 30 * time.Minute
	processWaitLimit  = 24 * time.Hour
)

// ErrProcessorGone is a change no plugin could take: none is running, or the
// one asked stopped while it worked. The Job asks again later.
var ErrProcessorGone = errors.New("no plugin that changes files is running")

// errNoRoom is a disk that cannot hold the plugin's copy beside the
// original right now. The Job waits as for a stopped plugin.
var errNoRoom = errors.New("not enough free space for the new copy")

// ProcessAsk is one file for a plugin to change.
type ProcessAsk struct {
	FileID int64
	// File is the video's full path. The plugin only reads it.
	File string
	// Work is the empty folder, full path, the plugin writes the new file in.
	Work  string
	Audio AudioPlan
	// Languages are the original's audio tracks' languages, in file order
	// ("" when the file names none).
	Languages []string
}

// ProcessMade is a plugin's answer: who made the file, and its name in the
// work folder.
type ProcessMade struct {
	Plugin string
	Name   string
}

// Processor changes new files after import with a plugin. HolyArrs owns the
// timing, the check and the swap; the plugin only writes a new file.
type Processor struct {
	Store *database.Store
	Live  *webserver.LiveHub
	// Call asks a plugin for the changed file. It answers ErrProcessorGone
	// (wrapped) when no plugin can take it right now; nil means none can.
	Call func(ctx context.Context, ask ProcessAsk) (ProcessMade, error)
	// AfterProcess runs once a file's change ended, whatever came of it,
	// for the work held back meanwhile (the subtitle search).
	AfterProcess func(ctx context.Context, fileID int64)
	// Inspect reads a video's tracks; nil uses mediafiles.Inspect.
	Inspect func(path string) (mediafiles.Info, error)
	// On says whether the held-back feature is on; nil reads the switch.
	On func() bool
	// Installed says whether a turned-on plugin holds files.process. With
	// none, imports are neither held nor queued; nil counts as yes.
	Installed func() bool
	Now func() time.Time

	q *jobs.Queue

	mu      sync.Mutex
	held    []*heldEvent
	endedAt map[int64]time.Time // files whose change ended lately, by when
	// heldFiles are the files an Event waits for, by when the wait began.
	heldFiles map[int64]time.Time
}

// processFailed is a change that ran and failed. It is not tried again on
// its own: the original stays and the reason is in History.
type processFailed struct{ why string }

func (e *processFailed) Error() string { return e.why }
func (e *processFailed) Final() bool   { return true }
func (e *processFailed) Code() string  { return "process_file_failed" }

func (p *Processor) on() bool {
	if p.On != nil {
		return p.On()
	}
	return startup.FeatureOn(startup.ProcessFiles)
}

// ready is on() and a plugin that changes files is installed.
func (p *Processor) ready() bool {
	return p.on() && (p.Installed == nil || p.Installed())
}

func (p *Processor) now() time.Time {
	if p.Now != nil {
		return p.Now().UTC()
	}
	return time.Now().UTC()
}

func (p *Processor) inspect(path string) (mediafiles.Info, error) {
	if p.Inspect != nil {
		return p.Inspect(path)
	}
	return mediafiles.Inspect(path)
}

// Register adds the Job kind to q.
func (p *Processor) Register(q *jobs.Queue) {
	p.q = q
	q.Handle(KindProcess, p.handle)
}

// Queue asks for one file's change. Each file has at most one live Job.
func (p *Processor) Queue(ctx context.Context, fileID int64) error {
	if p.q == nil {
		return errors.New("no job queue")
	}
	_, _, err := p.q.Enqueue(ctx, KindProcess, &domain.Subject{Type: "file", ID: fileID}, nil, processKey(fileID), domain.System)
	return err
}

func processKey(fileID int64) string { return KindProcess + ":" + strconv.FormatInt(fileID, 10) }

// ProcessResult is what a change Job did.
type ProcessResult struct {
	Plugin  string `json:"plugin,omitempty"`
	Skipped string `json:"skipped,omitempty"`
	Held    string `json:"held,omitempty"`
}

func (r ProcessResult) asMap() map[string]any {
	out := map[string]any{}
	for k, v := range map[string]string{"plugin": r.Plugin, "skipped": r.Skipped, "held": r.Held} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func (p *Processor) handle(ctx context.Context, r *jobs.Run) error {
	if r.Job.Subject == nil || r.Job.Subject.Type != "file" {
		return errors.New("process_file needs a file subject")
	}
	fileID, by := r.Job.Subject.ID, domain.Actor{Kind: "job", ID: r.Job.ID}
	res, err := p.Process(ctx, fileID, by)
	switch {
	case err == nil:
		r.SetResult(res.asMap())
	case ctx.Err() != nil:
		return err // stopped: the queue runs it again after the restart
	case errors.Is(err, ErrProcessorGone), errors.Is(err, errNoRoom):
		return p.waitForPlugin(ctx, r, err)
	default:
		p.failed(ctx, fileID, res.Plugin, err, by)
		err = &processFailed{why: err.Error()}
	}
	p.ended(ctx, fileID)
	return err
}

// waitForPlugin queues the change again a minute on and ends this Job. Each
// try is a new Job under the other of two keys, since this one is still live.
func (p *Processor) waitForPlugin(ctx context.Context, r *jobs.Run, gone error) error {
	fileID, since := r.Job.Subject.ID, p.now()
	if s, _ := r.Job.Params["wait_since"].(string); s != "" {
		if t, err := time.Parse(database.TimeLayout, s); err == nil {
			since = t
		}
	}
	if p.q == nil || p.now().Sub(since) >= processWaitLimit {
		err := fmt.Errorf("the plugin did not come back within a day: %w", gone)
		p.failed(ctx, fileID, "", err, domain.Actor{Kind: "job", ID: r.Job.ID})
		p.ended(ctx, fileID)
		return &processFailed{why: err.Error()}
	}
	key := processKey(fileID)
	if r.Job.DedupeKey != nil && *r.Job.DedupeKey == key {
		key += ":wait"
	}
	every := processRetryEvery
	if n, ok := r.Job.Params["wait_every_ms"].(float64); ok && n > 0 {
		every = min(2*time.Duration(n)*time.Millisecond, processRetryMax)
	}
	at := p.now().Add(every)
	params := map[string]any{"wait_since": database.FormatTime(since), "wait_every_ms": every.Milliseconds()}
	if _, _, err := p.q.EnqueueAt(ctx, KindProcess, r.Job.Subject, params, key, domain.System, at); err != nil {
		return err // the queue tries this Job again
	}
	r.SetResult(map[string]any{"waiting": gone.Error(), "next_try": database.FormatTime(at)})
	return nil
}

// Process has a plugin change one file, checks the new file and swaps it in.
// The original is never touched before the check passes, and it goes to
// Recently deleted. A file with nothing to change is skipped.
func (p *Processor) Process(ctx context.Context, fileID int64, by domain.Actor) (ProcessResult, error) {
	var res ProcessResult
	if !p.on() {
		res.Skipped = "changing files after import is turned off"
		return res, nil
	}
	if !p.ready() {
		res.Skipped = "no plugin that changes files is installed"
		return res, nil
	}
	t, err := mediafiles.ReadProcessTarget(ctx, p.Store.Read(), fileID)
	if errors.Is(err, sql.ErrNoRows) {
		res.Skipped = "the file is no longer in the Library"
		return res, nil
	} else if err != nil {
		return res, err
	}
	if t.Folder.LookOnly || t.Folder.Process.Empty() {
		res.Skipped = "the Library folder changes nothing after import"
		return res, nil
	}
	state, err := mediafiles.ProcessedState(ctx, p.Store.Read(), fileID)
	if err != nil {
		return res, err
	}
	if state == "done" {
		res.Skipped = "the file was already changed"
		return res, nil
	}
	live := filepath.Join(t.Folder.Path, filepath.FromSlash(t.File.RelativePath))
	before, err := os.Stat(live)
	if err != nil {
		return res, fmt.Errorf("the file could not be read: %w", err)
	}
	orig, err := p.inspect(live)
	if err != nil {
		return res, fmt.Errorf("the file's tracks could not be read: %w", err)
	}
	plan, change := planAudio(orig.Tracks, t.Folder.Process, t.Folder.NewTitleAudio)
	if !change {
		res.Skipped = "nothing to change"
		return res, nil
	}
	if p.Call == nil {
		return res, ErrProcessorGone
	}
	// The copy is written beside the original, so the disk holds both for a while.
	if err := checkSpace(t.Folder.Path, before.Size()); err != nil {
		return res, fmt.Errorf("%w: %v", errNoRoom, err)
	}
	work := filepath.Join(t.Folder.Path, importer.ProcessingDir, strconv.FormatInt(fileID, 10))
	if err := freshDir(work); err != nil {
		return res, fmt.Errorf("the work folder could not be made: %w", err)
	}
	defer os.RemoveAll(work)
	var langs []string
	for _, a := range tracksOfKind(orig.Tracks, "audio") {
		langs = append(langs, trackLanguage(a))
	}
	made, err := p.Call(ctx, ProcessAsk{FileID: fileID, File: live, Work: work, Audio: plan, Languages: langs})
	res.Plugin = made.Plugin
	if err != nil {
		return res, err
	}
	newFile, err := madeIn(work, made.Name)
	if err != nil {
		return res, err
	}
	if !strings.EqualFold(filepath.Ext(newFile), filepath.Ext(live)) {
		return res, errors.New("the new file is not the same kind of file as the original")
	}
	got, err := p.inspect(newFile)
	if err != nil {
		return res, fmt.Errorf("the new file's tracks could not be read: %w", err)
	}
	if err := checkProcessed(orig, got, plan); err != nil {
		return res, err
	}
	unlock, err := p.Store.LockFilesCtx(ctx)
	if err != nil {
		return res, err
	}
	defer unlock()
	// The plugin may have taken hours: a file that was renamed, replaced or
	// changed meanwhile is not the one it read.
	now, err2 := mediafiles.ReadProcessTarget(ctx, p.Store.Read(), fileID)
	after, err3 := os.Stat(live)
	if err2 != nil || err3 != nil || now.File.RelativePath != t.File.RelativePath || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		res.Skipped = "the file changed while the plugin worked"
		return res, nil
	}
	return p.swap(ctx, t, live, newFile, res, by)
}

// swap puts the checked new file in place and the original in the holding
// folder, then records both. The original keeps its links, so a torrent that
// still seeds from it is not touched.
func (p *Processor) swap(ctx context.Context, t mediafiles.ProcessTarget, live, newFile string, res ProcessResult, by domain.Actor) (ProcessResult, error) {
	now := p.now()
	held, err := importer.HoldPath(t.Folder.Path, t.File.RelativePath, now)
	if err != nil {
		return res, err
	}
	heldRel, err := filepath.Rel(t.Folder.Path, held)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(filepath.Dir(held), 0o777); err != nil {
		return res, fmt.Errorf("the holding folder could not be made: %w", err)
	}
	if err := os.Link(live, held); err != nil {
		if err := os.Rename(live, held); err != nil {
			return res, fmt.Errorf("the original could not be set aside: %w", err)
		}
	}
	if err := os.Rename(newFile, live); err != nil {
		return res, putBack(held, live, fmt.Errorf("the new file could not be put in place: %w", err))
	}
	facts := importer.InspectFacts(live, mediafiles.OriginalLanguageOf(ctx, p.Store.Read(), t.File.VersionID))
	f := t.File
	f.MediaInfo = maps.Clone(f.MediaInfo)
	if f.MediaInfo == nil {
		f.MediaInfo = map[string]any{}
	}
	maps.Copy(f.MediaInfo, facts)
	f.MediaInfo["processed_by"] = res.Plugin
	f.Languages = importer.InspectedLanguages(facts)
	if f.Languages == nil {
		f.Languages = []string{}
	}
	if fi, err := os.Stat(live); err == nil {
		f.Size = fi.Size()
	}
	var heldID int64
	err = p.Store.Write(ctx, func(tx *sql.Tx) error {
		var err error
		if heldID, err = mediafiles.HoldProcessedTx(tx, t.File, filepath.ToSlash(heldRel), by); err != nil {
			return err
		}
		if err := mediafiles.SetFileFactsTx(ctx, tx, f, now, by); err != nil {
			return err
		}
		return mediafiles.SetProcessedTx(ctx, tx, f.ID, "done", res.Plugin, "", now)
	})
	if err != nil {
		// Nothing was recorded: the original goes back.
		return res, putBack(held, live, err)
	}
	res.Held = filepath.ToSlash(heldRel)
	data := map[string]any{"file_id": f.ID, "plugin": res.Plugin, "held_file_id": heldID, "moved_to": res.Held}
	if importer.DeletesAtOnce(ctx, p.Store.Read()) && importer.DropHeld(ctx, p.Store, heldID, nil, by) {
		data["moved_to"], data["deleted"], res.Held = "", true, ""
	}
	name, plugin := filepath.Base(live), res.Plugin
	summary := fmt.Sprintf("Processed %s with %s", name, plugin)
	p.event(ctx, t, EventProcessed, summary, data, by)
	return res, nil
}

// failed records why a change could not be made; the original is as it was.
func (p *Processor) failed(ctx context.Context, fileID int64, plugin string, why error, by domain.Actor) {
	t, err := mediafiles.ReadProcessTarget(ctx, p.Store.Read(), fileID)
	if err != nil {
		return
	}
	msg := strings.ReplaceAll(why.Error(), t.Folder.Path+string(filepath.Separator), "")
	_ = p.Store.Write(ctx, func(tx *sql.Tx) error {
		return mediafiles.SetProcessedTx(ctx, tx, fileID, "failed", plugin, msg, p.now())
	})
	name := filepath.Base(t.File.RelativePath)
	summary := fmt.Sprintf("Could not process %s: %s", name, msg)
	if plugin != "" {
		summary = fmt.Sprintf("Could not process %s with %s: %s", name, plugin, msg)
	}
	p.event(ctx, t, EventProcessFailed, summary, map[string]any{"file_id": fileID, "plugin": plugin, "error": msg}, by)
}

func (p *Processor) event(ctx context.Context, t mediafiles.ProcessTarget, kind, summary string, data map[string]any, by domain.Actor) {
	slots, _ := mediafiles.SlotsHoldingFile(ctx, p.Store.Read(), t.File.ID)
	titleID := t.TitleID
	e := &domain.Event{Actor: by, Kind: kind, TitleID: &titleID, Summary: summary, Data: data, GroupKey: "file:" + strconv.FormatInt(t.File.ID, 10)}
	if len(slots) > 0 {
		e.SlotID = &slots[0]
		data["slot_ids"] = slots
	}
	if p.Store.AddEvent(ctx, e) == nil && p.Live != nil {
		p.Live.Publish("event", e)
	}
}

// freshDir makes dir, empty.
func freshDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o777)
}

// madeIn is the plugin's new file: a regular file directly in work, not a
// link to somewhere else.
func madeIn(work, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." {
		return "", errors.New("the plugin did not name a file in the work folder")
	}
	p := filepath.Join(work, name)
	fi, err := os.Lstat(p)
	if err != nil {
		return "", errors.New("the plugin's new file is not in the work folder")
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New("the plugin's new file is not a plain file")
	}
	return p, nil
}

// putBack returns the set-aside original to its place after a failed swap.
// When even that fails, the error says where the original is, so the owner
// can move it back by hand.
func putBack(held, live string, cause error) error {
	if err := os.Rename(held, live); err != nil {
		log.Printf("process: the original stays at %s, it could not go back to %s: %v", held, live, err)
		return fmt.Errorf("%w; the original is at %s", cause, held)
	}
	return cause
}
