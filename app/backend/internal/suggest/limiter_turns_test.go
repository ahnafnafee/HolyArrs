package suggest

import (
	"context"
	"errors"
	"testing"
	"time"
)

type askerKey struct{}

type refSource chan string

func (s refSource) List(_ context.Context, q Request) ([]Item, error) {
	s <- q.Ref
	return nil, nil
}

// Askers take turns, and a call that gives up leaves the queue.
func TestPacedTakesTurns(t *testing.T) {
	got := make(refSource, 8)
	p := &Paced{Source: got, Gap: 100 * time.Millisecond, Who: func(ctx context.Context) int64 {
		n, _ := ctx.Value(askerKey{}).(int64)
		return n
	}}
	queued := func() (n int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, q := range p.wait {
			n += len(q)
		}
		return n
	}
	ask := func(ctx context.Context, who int64, ref string, waiting int) {
		go func() { _, _ = p.List(context.WithValue(ctx, askerKey{}, who), Request{Ref: ref}) }()
		for queued() != waiting {
			time.Sleep(time.Millisecond)
		}
	}
	ctx := context.Background()
	leaving, leave := context.WithCancel(ctx)
	_, _ = p.List(context.WithValue(ctx, askerKey{}, int64(1)), Request{Ref: "a1"}) // goes at once
	ask(ctx, 1, "a2", 1)
	ask(leaving, 1, "gone", 2)
	ask(ctx, 1, "a3", 3)
	ask(ctx, 2, "b1", 4)
	leave()
	for _, want := range []string{"a1", "a2", "b1", "a3"} {
		select {
		case ref := <-got:
			if ref != want {
				t.Fatalf("got %s, want %s", ref, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s never went", want)
		}
	}
}

// One asker's waiting calls are capped; the pool builds (asker 0) are not.
func TestPacedCapsWaiting(t *testing.T) {
	p := &Paced{Source: make(refSource, 8), Gap: time.Hour, MaxWaiting: 2, Who: func(ctx context.Context) int64 {
		n, _ := ctx.Value(askerKey{}).(int64)
		return n
	}}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	_, _ = p.List(ctx, Request{}) // the first goes at once
	for _, who := range []int64{1, 1, 0, 0, 0} {
		go func() { _, _ = p.List(context.WithValue(ctx, askerKey{}, who), Request{}) }()
	}
	for {
		p.mu.Lock()
		n := len(p.wait[1]) + len(p.wait[0])
		p.mu.Unlock()
		if n == 5 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := p.List(context.WithValue(ctx, askerKey{}, int64(1)), Request{}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("third waiting call: %v", err)
	}
}
