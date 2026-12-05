package importer

import (
	"context"
	"path/filepath"
	"testing"
)

// Review offers a download whose one video is a followed link, and not one
// whose link is left alone when links are not followed.
func TestReviewFileOffersFollowedLink(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	name := "Some.Other.Name.2016.German.DL.1080p.BluRay.x264-GROUP/group-sn.mkv"
	setFilesSeen(t, w, name)
	linkOut(t, filepath.Join(w.dl, filepath.FromSlash(name)), t.TempDir())
	im := &Importer{Store: w.s}

	old := FollowLinks
	defer func() { FollowLinks = old }()
	FollowLinks = false
	if f := im.ReviewFile(ctx, w.dlID); f != "" {
		t.Fatalf("links not followed: %q", f)
	}
	FollowLinks = true
	if f := im.ReviewFile(ctx, w.dlID); filepath.Base(f) != "group-sn.mkv" {
		t.Fatalf("followed link: %q", f)
	}
}
