package plugins

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// DefaultFolderEvery is how often a plugin's missing folder is looked for.
const DefaultFolderEvery = time.Minute

// watchFolders starts the plugins that are off only because a chosen folder
// was missing (a share that was not mounted yet) once it is back: a first look
// when the app starts, then one every FolderEvery until ctx ends. It has its
// own goroutine, as opening a folder can hang while a file server is down, and
// neither the app's start nor the blocklist check may wait for that.
func (e *Engine) watchFolders(ctx context.Context) {
	every := e.FolderEvery
	if every <= 0 {
		every = DefaultFolderEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		e.startReturned(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// startReturned is one look of watchFolders. The start itself checks the lists,
// the approval and the folders again, as for every plugin.
func (e *Engine) startReturned(ctx context.Context) {
	if e.Runner == nil || outbound.Offline() || e.init() != nil {
		return
	}
	st, err := e.store.Load()
	if err != nil {
		return
	}
	for id, p := range st.Plugins {
		if !offForFolder(p) || !e.foldersBack(p) { // no lock is held while folders are opened
			continue
		}
		e.opMu.Lock()
		// The owner may have stopped or removed it since.
		if now, err := e.installed(id); err == nil && offForFolder(now) && ctx.Err() == nil {
			if err = e.store.SetEnabled(id, true, ""); err == nil {
				err = e.start(id)
			}
			if err != nil {
				log.Printf("plugins: %s not started after its folder came back: %v", id, err)
			} else {
				log.Printf("plugins: %s started: its folder is back", id)
			}
		}
		e.opMu.Unlock()
	}
}

// offForFolder says whether a plugin was turned off only because a chosen
// folder was missing or another one (never one the owner stopped).
func offForFolder(p *Installed) bool {
	return !p.Enabled && strings.HasPrefix(p.DisabledReason, ErrFolderMoved.Error())
}

// foldersBack says whether every folder p was approved for is the chosen one
// again. An approval without a noted share has only the folder's numbers, and
// another share can have the same ones, so on a share that is not enough here:
// the owner selects Save once, which notes the share.
func (e *Engine) foldersBack(p *Installed) bool {
	m := e.readManifest(p.ID)
	if m == nil || m.Version != p.Version {
		return false
	}
	a := approvalFor(p, m)
	if len(accessDiff(m, a)) > 0 {
		return false // waits for the owner's approval
	}
	open, err := openGrants(grantsFor(m, a), a)
	if err != nil {
		return false
	}
	back := true
	for _, f := range open {
		if !onShare(a.Grants[f.Name].Mount) && maybeOnShare(f.File) {
			back = false
		}
		f.File.Close()
	}
	return back
}
