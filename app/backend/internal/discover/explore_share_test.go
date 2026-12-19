package discover

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	engine "github.com/HolyArrs/holyarrs/app/backend/internal/suggest"
)

// One person with many lists waiting does not hold up another person's list.
func TestExploreListsShareTheQueue(t *testing.T) {
	l := &countLister{}
	e := &Explore{Store: noStore, Paced: &engine.Paced{Source: ListerSource{L: l}, Gap: 100 * time.Millisecond, Who: listAsker}}
	s := ExploreSource{E: e, Lister: l, Calls: &engine.Calls{}}
	ask := func(ctx context.Context, person int64, ref int) error {
		ctx = webserver.ContextWith(ctx, webserver.Caller{UserID: person})
		_, err := s.List(ctx, engine.Request{List: "collection", Kind: "movie", Ref: strconv.Itoa(ref)})
		return err
	}
	gone, cancel := context.WithCancel(context.Background())
	for i := range 40 {
		go func() { _ = ask(gone, 1, 100+i) }()
	}
	time.Sleep(50 * time.Millisecond)
	cancel() // the pages leave; their lists stay queued
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := ask(ctx, 2, 1); err != nil {
		t.Fatalf("second person's list: %v", err)
	}
}
