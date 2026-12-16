package library

import (
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// Files tagged with another pressing's release id are offered that pressing even
// when both pressings list the same song names (#2266).
func TestPressingHintFollowsReleaseTag(t *testing.T) {
	tr := []domain.PressingTrack{{Name: "One"}, {Name: "Two"}, {Name: "Three"}}
	ps := []domain.AlbumPressing{
		{Meta: domain.Meta{ID: 1}, MBID: "aaa", Name: "A", Chosen: true, Tracks: tr, TrackCount: 3},
		{Meta: domain.Meta{ID: 2}, MBID: "bbb", Name: "B", Tracks: tr, TrackCount: 3},
	}
	var files []importer.FoundMusicFile
	for _, n := range []string{"One", "Two", "Three"} {
		files = append(files, importer.FoundMusicFile{Tags: importer.FileTags{ReleaseID: "bbb", Title: n}})
	}
	h, ok := pressingHint(files, ps)
	if !ok || h.PressingID != 2 || h.Fits != 3 || h.Chosen != 0 {
		t.Fatalf("hint = %+v, %v", h, ok)
	}
}

// A release id most files carry, already read as a Pressing, is left to
// pressingHint; one carried by too few files offers nothing.
func TestTaggedPressingEdges(t *testing.T) {
	ps := []domain.AlbumPressing{{Meta: domain.Meta{ID: 1}, MBID: "aaa", Chosen: true}}
	tag := func(rel string) importer.FoundMusicFile {
		return importer.FoundMusicFile{Tags: importer.FileTags{ReleaseID: rel, Album: "X"}}
	}
	if _, ok := taggedPressing([]importer.FoundMusicFile{tag("AAA"), tag("aaa")}, ps, ""); ok {
		t.Error("offered a Pressing already read")
	}
	if _, ok := taggedPressing([]importer.FoundMusicFile{tag("bbb"), tag(""), tag(""), tag("")}, ps, ""); ok {
		t.Error("offered on one file of four")
	}
	if _, ok := taggedPressing(nil, ps, ""); ok {
		t.Error("offered on no files")
	}
	h, ok := taggedPressing([]importer.FoundMusicFile{tag("BBB"), tag("bbb"), tag("ccc")}, ps, "")
	if !ok || h.Release != "bbb" || h.Fits != 2 || h.Files != 3 || h.PressingName != "X" {
		t.Errorf("got %+v %v", h, ok)
	}
	// Tagged with another album's release group: not this album's Pressing.
	other := importer.FoundMusicFile{Tags: importer.FileTags{ReleaseID: "bbb", ReleaseGroupID: "rg2"}}
	if _, ok := taggedPressing([]importer.FoundMusicFile{other, other}, ps, "rg1"); ok {
		t.Error("offered a release of another album")
	}
	// Two stray copies of a twelve-track album do not offer to move it.
	big := []domain.AlbumPressing{{Meta: domain.Meta{ID: 1}, MBID: "aaa", Chosen: true, TrackCount: 12}}
	if _, ok := taggedPressing([]importer.FoundMusicFile{tag("bbb"), tag("bbb")}, big, ""); ok {
		t.Error("two stray copies offered a switch")
	}
}

func TestClosestTrackBySong(t *testing.T) {
	ts := []namedTrack{{1, "Jingle Bells"}, {2, "The Christmas Song (Merry Christmas to You)"}}
	if got := closestTrack(ts, "Jingle Bells"); got != 1 {
		t.Errorf("got %d", got)
	}
	if got := closestTrack(ts, ""); got != 0 {
		t.Errorf("empty title got %d", got)
	}
	if got := closestTrack(nil, "Jingle Bells"); got != 0 {
		t.Errorf("no tracks got %d", got)
	}
}
