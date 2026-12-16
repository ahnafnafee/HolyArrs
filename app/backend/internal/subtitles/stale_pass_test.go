package subtitles

import (
	"context"
	"encoding/json"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// #1851: the stale pass reads each title's wishes once and answers exactly
// like WishFor, keeping the order episode, Version, title, default.
func TestStalePassResolvesEachTitleOnce(t *testing.T) {
	b := subPinSeed(t)
	ctx := context.Background()
	db := b.f.st.Read()
	by := domain.System
	for _, w := range []struct {
		ver, item int64
		lang      string
	}{{0, 0, "fr"}, {b.showVer, 0, "de"}, {0, b.epItem[5], "es"}} {
		if err := SetWish(ctx, b.f.st, b.show, w.ver, w.item, []Want{{Language: w.lang}}, false, by); err != nil {
			t.Fatal(err)
		}
	}
	res := newWishResolver(ctx, db)
	check := func(title, ver, item int64) {
		t.Helper()
		want, werr := WishFor(ctx, db, title, ver, item)
		got, gerr := res.For(ctx, title, ver, item)
		a, _ := json.Marshal(want)
		c, _ := json.Marshal(got)
		if (werr == nil) != (gerr == nil) || string(a) != string(c) {
			t.Fatalf("title %d ver %d item %d: got %s %v, want %s %v", title, ver, item, c, gerr, a, werr)
		}
	}
	for _, it := range b.epItem {
		check(b.show, b.showVer, it)
		check(b.show, b.showVer+9999, it)
	}
	for _, m := range b.movies {
		check(m, 0, 0)
	}
	check(b.f.artist, 0, 0)
	if want := 2 + len(b.movies); res.loads != want {
		t.Fatalf("%d title reads, want %d (one per title)", res.loads, want)
	}
}
