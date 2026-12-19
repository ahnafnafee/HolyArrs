package suggest

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// Paced is a Source that lets one call through per Gap, shared by every pool
// build on the server. It is the pool job's own limit, apart from the
// per-person Explore limit. Waiting calls take turns by asker, so one asker
// with a long queue does not hold up the others.
type Paced struct {
	Source Source
	// Gap is the time between calls; zero or less means 2 seconds.
	Gap time.Duration
	// Burst is how many calls may go at once after a quiet spell, at least 1.
	// The long-run rate stays one per Gap.
	Burst int
	// Who names a call's asker (nil: everyone is asker 0).
	Who func(context.Context) int64
	// MaxWaiting is the most calls one asker other than 0 may have waiting;
	// more get ErrQueueFull at once (0: no limit).
	MaxWaiting int
	mu         sync.Mutex
	next       time.Time
	// wait holds each asker's calls in order; turn is whose go comes next.
	wait  map[int64][]chan struct{}
	turn  []int64
	timer *time.Timer
	// Calls counts the calls let through.
	Calls int
}

// ErrQueueFull: the asker already has MaxWaiting calls waiting.
var ErrQueueFull = errors.New("too many lookups waiting; try again soon")

// List waits for its turn, then asks the Source.
func (p *Paced) List(ctx context.Context, q Request) ([]Item, error) {
	var who int64
	if p.Who != nil {
		who = p.Who(ctx)
	}
	ready := make(chan struct{})
	p.mu.Lock()
	if p.wait == nil {
		p.wait = map[int64][]chan struct{}{}
	}
	if who != 0 && p.MaxWaiting > 0 && len(p.wait[who]) >= p.MaxWaiting {
		p.mu.Unlock()
		return nil, ErrQueueFull
	}
	if len(p.wait[who]) == 0 {
		p.turn = append(p.turn, who)
	}
	p.wait[who] = append(p.wait[who], ready)
	p.release()
	p.mu.Unlock()
	select {
	case <-ready:
	case <-ctx.Done():
		if p.leave(who, ready) {
			return nil, ctx.Err()
		}
		// Let through at the same moment: the slot is spent either way.
	}
	return p.Source.List(ctx, q)
}

// release lets waiting calls go while a slot is due, one asker after the
// other, and sets the timer for the next slot. p.mu is held.
func (p *Paced) release() {
	gap := p.Gap
	if gap <= 0 {
		gap = 2 * time.Second
	}
	burst := max(p.Burst, 1)
	for len(p.turn) > 0 {
		now := time.Now()
		at := p.next
		if floor := now.Add(-time.Duration(burst-1) * gap); at.Before(floor) {
			at = floor
		}
		if d := at.Sub(now); d > 0 {
			if p.timer == nil {
				p.timer = time.AfterFunc(d, func() {
					p.mu.Lock()
					defer p.mu.Unlock()
					p.timer = nil
					p.release()
				})
			}
			return
		}
		who := p.turn[0]
		p.turn = p.turn[1:]
		q := p.wait[who]
		close(q[0])
		if len(q) > 1 {
			p.wait[who] = q[1:]
			p.turn = append(p.turn, who)
		} else {
			delete(p.wait, who)
		}
		p.next = at.Add(gap)
		p.Calls++
	}
}

// leave takes a call that gave up out of the queue; it uses no slot.
func (p *Paced) leave(who int64, ready chan struct{}) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	q := p.wait[who]
	i := slices.Index(q, ready)
	if i < 0 {
		return false
	}
	if q = slices.Delete(q, i, i+1); len(q) > 0 {
		p.wait[who] = q
		return true
	}
	delete(p.wait, who)
	p.turn = slices.DeleteFunc(p.turn, func(x int64) bool { return x == who })
	return true
}
