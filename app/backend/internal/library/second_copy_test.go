package library

import (
	"context"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// The copy beside the main one is the 4K one, or the 1080p one when the main
// copy is 4K; switched off, or with no 4K Pick rules to use, there is none.
func TestSecondCopy(t *testing.T) {
	t.Parallel()
	s := open(t)
	ctx := context.Background()
	db := s.Read()
	fourK := presetID(t, s, mediafiles.FourKName)
	ge := presetID(t, s, mediafiles.GoodEverydayName)
	if _, _, ok, err := SecondCopy(ctx, db, "movie", Copies{}, ge, false, ""); ok || err != nil {
		t.Fatalf("switched off gave a copy: %v %v", ok, err)
	}
	v, main4K, ok, err := SecondCopy(ctx, db, "movie", Copies{FourK: true}, ge, false, "")
	if err != nil || !ok || main4K || !v.FourK || v.PickRulesID != fourK || v.Label != mediafiles.FourKName {
		t.Fatalf("plain main: %+v %v %v %v", v, main4K, ok, err)
	}
	v, main4K, ok, err = SecondCopy(ctx, db, "show", Copies{FourK: true}, fourK, false, "")
	if err != nil || !ok || !main4K || v.FourK || v.Label != PlainCopyLabel || v.PickRulesID != ge {
		t.Fatalf("4K main: %+v %v %v %v", v, main4K, ok, err)
	}
	v, _, ok, _ = SecondCopy(ctx, db, "movie", Copies{FourK: true, Rules: fourK}, ge, true, "")
	if !ok || v.PickRulesID != ge {
		t.Fatalf("1080p copy took the 4K rules: %+v", v)
	}
}
