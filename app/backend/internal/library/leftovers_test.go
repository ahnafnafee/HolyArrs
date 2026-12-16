package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func putAll(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, r := range rels {
		writeFile(t, filepath.Join(root, filepath.FromSlash(r)), r)
	}
}

// #2063: deleting a movie with its files takes the artwork and metadata
// a media server wrote, so the movie folder goes; a restore brings them
// back. With a found video left in the folder its artwork stays.
func TestDeleteMovieTakesArtwork(t *testing.T) {
	for _, found := range []bool{false, true} {
		svc, _, lf, id, fs := deleteWorld(t)
		ctx := context.Background()
		const d = "Dune - Part Two (2024)/"
		if !found {
			_ = os.Remove(filepath.Join(lf.Path, filepath.FromSlash(fs[2].RelativePath)))
		}
		art := []string{d + "movie.nfo", d + "poster.jpg", d + "fanart.jpg", d + "Dune - Part Two (2024) 1080p BluRay-thumb.jpg",
			d + "extrafanart/fanart1.jpg", d + "metadata/old copy.jpg"}
		putAll(t, lf.Path, append(art, d+"my notes.txt", "poster.jpg")...)
		p, err := svc.Remove(ctx, id, RemoveChoice{DeleteFiles: true}, true, domain.System)
		if err != nil || len(p.Held) != 2 {
			t.Fatalf("%v %+v", err, p)
		}
		for _, f := range art {
			// A file's own artwork always goes; the folder's only once no video stays.
			own := f == d+"Dune - Part Two (2024) 1080p BluRay-thumb.jpg" || f == d+"metadata/old copy.jpg"
			if onDisk(lf, f) != (found && !own) {
				t.Errorf("found %v: %s on disk = %v", found, f, onDisk(lf, f))
			}
		}
		if !onDisk(lf, d+"my notes.txt") || !onDisk(lf, "poster.jpg") {
			t.Errorf("found %v: a person's file went", found)
		}
		if found {
			continue
		}
		var ids []int64
		for _, h := range p.Held {
			ids = append(ids, h.FileID)
		}
		if _, _, err := svc.RestoreHeld(ctx, ids, "", domain.System); err != nil {
			t.Fatal(err)
		}
		for _, f := range art {
			if !onDisk(lf, f) {
				t.Errorf("not restored: %s", f)
			}
		}
	}
}

// #2063: deleting an album with its files takes its cover once no track of
// it stays, so the album folder goes; the artist's other albums keep theirs.
func TestDeleteAlbumTakesCover(t *testing.T) {
	svc, lf, id := adoptedLabBand(t)
	ctx := context.Background()
	const mid = "Lab Band/Lab Band - Middle (2018)/"
	putAll(t, lf.Path, mid+"album.nfo", "Lab Band/Old Days (2010)/folder.jpg", "Lab Band/folder.jpg")
	album := partOf(t, svc, id, rgMid)
	p, err := svc.RemoveEpisodes(ctx, id, RemoveScope{AlbumID: &album}, RemoveChoice{DeleteFiles: true}, true, domain.System)
	if err != nil || len(p.Held) == 0 {
		t.Fatalf("%v %+v", err, p)
	}
	if onDisk(lf, mid+"cover.jpg") || onDisk(lf, mid+"album.nfo") || onDisk(lf, mid) {
		t.Error("the album's cover or folder stayed")
	}
	if !onDisk(lf, "Lab Band/Old Days (2010)/folder.jpg") || !onDisk(lf, "Lab Band/folder.jpg") {
		t.Error("another album's or the artist's art went")
	}
}
