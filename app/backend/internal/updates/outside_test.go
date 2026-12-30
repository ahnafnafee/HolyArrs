package updates

import (
	"context"
	"testing"
)

func TestOutsideCallsStatus(t *testing.T) {
	ctx := context.Background()
	t.Setenv("HOLYARRS_OFFLINE", "")
	t.Setenv("HOLYARRS_UPDATE_CHECK", "")
	e := newWorld(t).e
	e.MetadataOn, e.AddonUpdatesOn = func() bool { return false }, func() bool { return true }
	if o := e.outside(ctx); o.Offline || o.Metadata != "off" || o.AddonUpdates != "on" || o.UpdateCheck != "on" {
		t.Fatalf("outside = %+v", o)
	}
	if err := e.SaveSetting(ctx, settingUpdateURL, "https://example.com/feed"); err != nil {
		t.Fatal(err)
	}
	if o := e.outside(ctx); o.UpdateCheck != "off" {
		t.Fatalf("own release feed: outside = %+v", o)
	}
	t.Setenv("HOLYARRS_OFFLINE", "on")
	if o := e.outside(ctx); !o.Offline || o.Metadata != "offline" || o.AddonUpdates != "offline" || o.UpdateCheck != "offline" {
		t.Fatalf("offline: outside = %+v", o)
	}
	if u := e.Update(ctx); u.On || !u.Offline {
		t.Fatalf("offline: update = %+v; want off and offline", u)
	}
}
