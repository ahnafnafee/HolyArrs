package library

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// variousArtistsID is MusicBrainz's "Various Artists", which says nothing
// about whose folder a compilation sits in.
const variousArtistsID = "89ad4ac3-39f7-470e-963a-56509c546377"

// maxTagSamples is how many files of an artist folder have their tags read:
// one per album folder (and one loose file), so one odd album cannot decide.
const maxTagSamples = 8

// artistCandidates is what a music folder's artist lookup found.
type artistCandidates struct {
	found []metadata.Artist
	// tagged holds the ids the files' tags vouch for: those candidates are sure.
	tagged map[string]bool
	// full: found[0] came from an id lookup and already holds its album list.
	full bool
	// The artist folder's audio files, when the tags were read.
	files, loose []AdoptVideo
	dirs         []albumDir
}

// listing is the artist folder's audio files: listed once, before the
// lookup when tags are read, else only for a folder that matched.
func (c artistCandidates) listing(root, folder string) ([]AdoptVideo, []albumDir, []AdoptVideo) {
	if c.files == nil {
		c.files = listAudio(root, folder, maxArtistFiles)
		c.dirs, c.loose = albumDirs(folder, c.files)
	}
	return c.files, c.dirs, c.loose
}

// musicArtistCandidates looks the artist up by the id its files' tags agree
// on, and otherwise by the folder name. An id MusicBrainz cannot answer for,
// or tags that name two artists equally (a duet album), fall back to the name
// search, where a result one of those ids names is sure.
func musicArtistCandidates(ctx context.Context, artists metadata.ArtistProvider, root string, folder string, readTags bool) (artistCandidates, error) {
	var ids []string
	var c artistCandidates
	if readTags {
		c.files = listAudio(root, folder, maxArtistFiles)
		c.dirs, c.loose = albumDirs(folder, c.files)
		ids = taggedArtistIDs(ctx, root, c.dirs, c.loose)
		if len(ids) == 1 {
			a, err := mbRetry(ctx, func(ctx context.Context) (metadata.Artist, error) { return artists.Artist(ctx, ids[0]) })
			if err == nil {
				c.found, c.tagged, c.full = []metadata.Artist{a}, map[string]bool{a.MBID: true}, true
				return c, nil
			}
			// A server that is down is scanned again later; any other failure
			// (an id MusicBrainz dropped) leaves it to the name search.
			if ctx.Err() != nil || MetadataDown(err) {
				return artistCandidates{}, err
			}
			ids = nil
		}
	}
	found, err := mbRetry(ctx, func(ctx context.Context) ([]metadata.Artist, error) { return artists.SearchArtists(ctx, folder) })
	if err != nil {
		return artistCandidates{}, err
	}
	// A tied id only counts when its name also fits the folder: exactly one may.
	c.found = found
	for _, a := range found {
		for _, id := range ids {
			if strings.EqualFold(a.MBID, id) && artistScore(folder, a) >= MatchUnsure {
				if c.tagged != nil {
					c.tagged = nil
					return c, nil
				}
				c.tagged = map[string]bool{a.MBID: true}
			}
		}
	}
	return c, nil
}

// taggedArtistIDs reads the biggest file of each album folder (and one loose
// file), at most maxTagSamples. Each file votes for its album artist ids, or
// its track artist ids without them; Various Artists does not vote. One id
// with more than half the votes is returned alone; otherwise the ids sharing
// the top count (several for a duet album), or none.
func taggedArtistIDs(ctx context.Context, root string, dirs []albumDir, loose []AdoptVideo) []string {
	var sample []AdoptVideo
	for _, d := range dirs {
		if len(d.files) > 0 {
			sample = append(sample, d.files[0])
		}
	}
	if len(loose) > 0 {
		sample = append(sample, loose[0])
	}
	if len(sample) > maxTagSamples {
		sample = sample[:maxTagSamples]
	}
	votes := map[string]int{}
	voters := 0
	for _, f := range sample {
		if ctx.Err() != nil {
			return nil
		}
		tg, err := importer.ReadFileTags(filepath.Join(root, filepath.FromSlash(f.Path)))
		if err != nil {
			continue
		}
		list := tg.AlbumArtistID
		if list == "" {
			list = tg.ArtistID
		}
		voted := false
		for _, id := range strings.Fields(list) {
			if id != variousArtistsID {
				votes[id]++
				voted = true
			}
		}
		if voted {
			voters++
		}
	}
	top, best := []string(nil), 0
	for id, n := range votes {
		switch {
		case n > best:
			top, best = []string{id}, n
		case n == best:
			top = append(top, id)
		}
	}
	if best*2 <= voters {
		return nil
	}
	return top
}
