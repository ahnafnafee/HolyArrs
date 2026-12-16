package discover

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Turning the extras on asks again at once instead of keeping the
// "off" answer for five minutes (#1325).
func TestServiceTopForgetMisses(t *testing.T) {
	var c ServiceTopCache
	calls := 0
	off := func(context.Context, string) (metadata.ServiceTop, error) {
		calls++
		return metadata.ServiceTop{}, metadata.ErrSourceOff
	}
	on := func(context.Context, string) (metadata.ServiceTop, error) {
		calls++
		return metadata.ServiceTop{Services: []metadata.ServiceTopList{{Service: "netflix"}}}, nil
	}
	ctx := context.Background()
	if _, err := c.Get(ctx, "US", off); !metadata.SourceOff(err) {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, "US", on); !metadata.SourceOff(err) || calls != 1 {
		t.Fatalf("the miss is kept until forgotten: %v %d", err, calls)
	}
	c.ForgetMisses()
	if l, err := c.Get(ctx, "US", on); err != nil || len(l.Services) != 1 || calls != 2 {
		t.Fatalf("after forget: %v %d", err, calls)
	}
	c.ForgetMisses() // a good list stays
	if _, err := c.Get(ctx, "US", off); err != nil || calls != 2 {
		t.Fatalf("good list kept: %v %d", err, calls)
	}
}
