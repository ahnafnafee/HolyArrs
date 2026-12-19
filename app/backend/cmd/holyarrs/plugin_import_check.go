package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"

	"github.com/HolyArrs/holyarrs/app/backend/internal/health"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins"
	"github.com/HolyArrs/holyarrs/app/backend/internal/plugins/hooks"
)

// importCheckTrouble remembers the plugins whose last import check failed
// (no answer in time, a bad answer, or the plugin stopped), for the health
// check. A good answer from the plugin clears it.
type importCheckTrouble struct {
	mu  sync.Mutex
	bad map[string]string
}

func (t *importCheckTrouble) set(plugin, why string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.bad == nil {
		t.bad = map[string]string{}
	}
	t.bad[plugin] = why
}

func (t *importCheckTrouble) clear(plugin string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.bad, plugin)
}

// Now is each plugin with a failed check and why.
func (t *importCheckTrouble) Now() map[string]string {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[string]string, len(t.bad))
	for k, v := range t.bad {
		out[k] = v
	}
	return out
}

// wireImportCheck lets plugins with sources.import-check look at a finished
// download before it is imported. Every live plugin is asked; the strictest
// answer wins (reject, review, wait, replace, then pass). A plugin that is down, too
// slow or answers badly shows in Health until it answers again; the import
// goes on, or waits in Review when the owner chose that for the plugin.
func wireImportCheck(im *importer.Importer, b *hooks.Broker, engine func() *plugins.Engine, he *health.Engine) *importCheckTrouble {
	trouble := &importCheckTrouble{}
	he.PluginTrouble = trouble.Now
	im.Check = func(ctx context.Context, ask importer.CheckAsk) importer.CheckAnswer {
		var holders []string
		if e := engine(); e != nil {
			holders = e.ImportCheckHolders()
		}
		extra := checkExtra{waiting: ask.Waiting, gone: func(id string) bool {
			e := engine()
			return e != nil && !e.ChecksImports(id)
		}, replaceDir: func(id, folder, path string) (string, error) {
			e := engine()
			if e == nil {
				return "", errors.New("plugins are not running")
			}
			return e.ReplaceDir(id, folder, path)
		}}
		return checkAll(ctx, b, holders, func(id string) hooks.ImportCheckJob { return importCheckJob(ask, engine(), id) }, trouble, extra)
	}
	// A plugin looks only when one checks imports now, or one whose owner
	// chose to hold downloads it cannot check is set up (checkAll).
	im.CheckOn = func() bool {
		if len(b.Providers(hooks.ImportCheck)) > 0 {
			return true
		}
		e := engine()
		return e != nil && len(e.ImportCheckHolders()) > 0
	}
	return trouble
}

// checkExtra is what the wait and replace answers need.
type checkExtra struct {
	// waiting are the plugins that answered wait the last time: one that is
	// restarting or slow is still waited for.
	waiting []string
	// gone says a plugin was turned off, removed or lost its approval, so
	// it is not coming back to be waited for.
	gone       func(plugin string) bool
	replaceDir func(plugin, folder, path string) (string, error)
}

// checkAll asks every live import-check plugin about one download and
// returns the strictest answer. holders are the plugins whose owner chose
// to hold the download when they cannot answer.
func checkAll(ctx context.Context, b *hooks.Broker, holders []string, job func(id string) hooks.ImportCheckJob, trouble *importCheckTrouble, extra checkExtra) importer.CheckAnswer {
	ids := b.Providers(hooks.ImportCheck)
	slices.Sort(ids)
	if extra.gone != nil {
		extra.waiting = slices.DeleteFunc(slices.Clone(extra.waiting), extra.gone)
	}
	out := importer.CheckAnswer{Answer: importer.CheckPass}
	// A plugin whose owner chose to hold when it cannot answer, and that
	// is not running at all, holds the download too.
	for _, id := range holders {
		if !slices.Contains(ids, id) && !slices.Contains(extra.waiting, id) {
			trouble.set(id, hooks.ErrNoProvider.Error())
			out = stricter(out, importer.CheckAnswer{Answer: importer.CheckReview, Reason: id + ": could not check it: " + hooks.ErrNoProvider.Error()})
		}
	}
	hold := false
	waitFor := func(id, reason string) {
		hold = hold || slices.Contains(holders, id)
		if !slices.Contains(out.Waiting, id) {
			out.Waiting = append(out.Waiting, id)
		}
		out = stricter(out, importer.CheckAnswer{Answer: importer.CheckWait, Reason: reason, Waiting: out.Waiting})
	}
	for _, id := range extra.waiting {
		if !slices.Contains(ids, id) {
			trouble.set(id, hooks.ErrNoProvider.Error())
			waitFor(id, id+": "+hooks.ErrNoProvider.Error())
		}
	}
	// Every plugin is asked at once, so several never add up their waits.
	answers := make([]hooks.ImportCheckAnswer, len(ids))
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() { answers[i], errs[i] = hooks.CheckImport(ctx, b, id, job(id)) })
	}
	wg.Wait()
	if ctx.Err() != nil {
		// Stopping or cancelled: no plugin failed, and nothing is held for it.
		return importer.CheckAnswer{Answer: importer.CheckPass}
	}
	trouble.keep(slices.Concat(ids, holders, extra.waiting))
	for i, id := range ids {
		a, err := answers[i], errs[i]
		dir := ""
		if err == nil && a.Answer == importer.CheckReplace {
			if extra.replaceDir == nil {
				err = errors.New("replacing files is not set up")
			} else {
				dir, err = extra.replaceDir(id, a.Folder, a.Path)
			}
		}
		if err != nil {
			trouble.set(id, err.Error())
			if slices.Contains(extra.waiting, id) {
				waitFor(id, id+": "+err.Error())
				continue
			}
			if slices.Contains(holders, id) {
				out = stricter(out, importer.CheckAnswer{Answer: importer.CheckReview, Reason: id + ": could not check it: " + err.Error()})
			}
			continue
		}
		trouble.clear(id)
		reason := id
		if a.Reason != "" {
			reason += ": " + a.Reason
		}
		if a.Answer == importer.CheckWait {
			waitFor(id, reason)
			continue
		}
		out = stricter(out, importer.CheckAnswer{Answer: a.Answer, Reason: reason, Dir: dir, Waiting: out.Waiting})
	}
	out.Hold = hold
	return out
}

// stricter is the stricter of two answers; on a tie the first stays.
func stricter(a, b importer.CheckAnswer) importer.CheckAnswer {
	if strictness(b.Answer) > strictness(a.Answer) {
		return b
	}
	return a
}

func strictness(answer string) int {
	switch answer {
	case importer.CheckReject:
		return 4
	case importer.CheckReview:
		return 3
	case importer.CheckWait:
		return 2
	case importer.CheckReplace:
		return 1
	}
	return 0
}

// importCheckJob is what plugin id is handed: the download, and its files
// only where they sit in a folder the owner gave that plugin.
func importCheckJob(ask importer.CheckAsk, e *plugins.Engine, plugin string) hooks.ImportCheckJob {
	j := hooks.ImportCheckJob{DownloadID: ask.Download.ID, Protocol: ask.Protocol, Kind: ask.Kind, Title: ask.Title}
	if ask.Download.ReleaseID != nil {
		j.ReleaseID = *ask.Download.ReleaseID
	}
	if ask.Kind == "album" {
		j.Artist, j.Album = ask.Title, ask.Album
	}
	for _, t := range ask.Tracks {
		j.Tracks = append(j.Tracks, hooks.ImportCheckTrack{Disc: t.Disc, Number: t.Number, Title: t.Title, Seconds: t.Seconds})
	}
	j.Files = checkFiles(e, plugin, ask.Files)
	j.ImportFiles = checkFiles(e, plugin, ask.Import)
	return j
}

// checkFiles names the files that sit in a folder the owner gave the plugin.
func checkFiles(e *plugins.Engine, plugin string, paths []string) []hooks.ImportCheckFile {
	out := []hooks.ImportCheckFile{}
	for _, p := range paths {
		if e == nil {
			continue
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		if name, rel, ok := e.FolderOf(plugin, real); ok {
			out = append(out, hooks.ImportCheckFile{Folder: name, Path: rel})
		}
	}
	return out
}

// keep forgets the plugins that no longer check imports (removed, stopped
// for good, or no longer granted), so Health does not warn about them.
func (t *importCheckTrouble) keep(ids []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.bad {
		if !slices.Contains(ids, id) {
			delete(t.bad, id)
		}
	}
}
