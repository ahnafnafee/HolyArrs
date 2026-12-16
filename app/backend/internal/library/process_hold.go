package library

import (
	"context"
	"log"
	"slices"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// processHoldLimit is how long an import's media-server refresh and
// subtitle search wait for its files' changes. A change that takes longer
// (a long copy, a stopped plugin) lets them go with the original, and the
// media server is told again once the change ends.
var processHoldLimit = 15 * time.Minute

// heldEvent is an import Event one listener has not been given yet, until
// its files' changes end.
type heldEvent struct {
	files   map[int64]bool
	e       domain.Event
	deliver func(domain.Event)
	timer   *time.Timer
}

func isImport(e domain.Event) bool { return e.Kind == "import_done" || e.Kind == "import_partly_done" }

// OnEvent queues a change for each new file of an import whose Library
// folder asks for one.
func (p *Processor) OnEvent(e domain.Event) {
	if !isImport(e) || !p.ready() {
		return
	}
	ctx := context.Background()
	for _, id := range p.toProcess(ctx, e) {
		if err := p.Queue(ctx, id); err != nil {
			log.Printf("process: file %d not queued: %v", id, err)
		}
	}
}

// Hold keeps an import Event from a listener (the media-server refresh, the
// subtitle search) until the changes of its files end, for at most
// processHoldLimit, then gives it with deliver. It reports whether it kept
// the Event; when not, the listener takes it now.
func (p *Processor) Hold(e domain.Event, deliver func(domain.Event)) bool {
	if !isImport(e) || !p.ready() {
		return false
	}
	files := p.toProcess(context.Background(), e)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.heldFiles == nil {
		p.heldFiles = map[int64]time.Time{}
	}
	h := &heldEvent{files: map[int64]bool{}, e: e, deliver: deliver}
	for _, id := range files {
		// A change can end before a listener sees the Event.
		if _, done := p.endedAt[id]; !done {
			h.files[id] = true
			p.heldFiles[id] = p.now()
		}
	}
	if len(h.files) == 0 {
		return false
	}
	h.timer = time.AfterFunc(processHoldLimit, func() { p.release(h) })
	p.held = append(p.held, h)
	return true
}

// release gives a held Event to its listener, once.
func (p *Processor) release(h *heldEvent) {
	p.mu.Lock()
	i := slices.Index(p.held, h)
	if i >= 0 {
		p.held = slices.Delete(p.held, i, i+1)
	}
	p.mu.Unlock()
	if i >= 0 {
		h.timer.Stop()
		h.deliver(h.e)
	}
}

// ended lets go of what waited for a file's change, and runs the work the
// hold may have kept back.
func (p *Processor) ended(ctx context.Context, fileID int64) {
	now := p.now()
	var ready []*heldEvent
	p.mu.Lock()
	if p.endedAt == nil {
		p.endedAt = map[int64]time.Time{}
	}
	for id, at := range p.endedAt {
		if now.Sub(at) > 2*processHoldLimit {
			delete(p.endedAt, id)
		}
	}
	p.endedAt[fileID] = now
	_, wasHeld := p.heldFiles[fileID]
	delete(p.heldFiles, fileID)
	p.held = slices.DeleteFunc(p.held, func(h *heldEvent) bool {
		delete(h.files, fileID)
		if len(h.files) == 0 {
			ready = append(ready, h)
			return true
		}
		return false
	})
	p.mu.Unlock()
	for _, h := range ready {
		h.timer.Stop()
		h.deliver(h.e)
	}
	// A held Event already gave its listeners the file, now or when the hold
	// ran out. Only a hold lost on a restart leaves the work to do here.
	if !wasHeld && p.AfterProcess != nil {
		p.AfterProcess(ctx, fileID)
	}
}

// toProcess lists the new files of an import Event whose Library folder asks
// for a change and that were not changed yet.
func (p *Processor) toProcess(ctx context.Context, e domain.Event) []int64 {
	slots := eventSlots(e)
	if len(slots) == 0 {
		return nil
	}
	files, err := mediafiles.FilesInSlots(ctx, p.Store.Read(), slots)
	if err != nil {
		return nil
	}
	var out []int64
	for _, id := range files {
		t, err := mediafiles.ReadProcessTarget(ctx, p.Store.Read(), id)
		if err != nil || t.Folder.LookOnly || t.Folder.Process.Empty() {
			continue
		}
		if state, err := mediafiles.ProcessedState(ctx, p.Store.Read(), id); err == nil && state == "" {
			out = append(out, id)
		}
	}
	return out
}

// eventSlots are the Slots an import Event placed files in.
func eventSlots(e domain.Event) []int64 {
	var out []int64
	for _, k := range []string{"placed_slot_ids", "slot_ids"} {
		switch raw := e.Data[k].(type) {
		case []any:
			for _, x := range raw {
				switch n := x.(type) {
				case float64:
					out = append(out, int64(n))
				case int64:
					out = append(out, n)
				}
			}
		case []int64:
			out = append(out, raw...)
		}
	}
	if len(out) == 0 && e.SlotID != nil {
		out = []int64{*e.SlotID}
	}
	return out
}
