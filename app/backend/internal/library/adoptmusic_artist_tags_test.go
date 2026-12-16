package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type artistTagMusic struct {
	*fakeMusic
	searches  int
	searchErr error
}

func (m *artistTagMusic) SearchArtists(ctx context.Context, name string) ([]metadata.Artist, error) {
	m.searches++
	if m.searchErr != nil {
		return nil, m.searchErr
	}
	return m.fakeMusic.SearchArtists(ctx, name)
}

func artistLookups(fm *fakeMusic) int {
	n := 0
	for _, call := range fm.calls {
		if strings.HasPrefix(call, "artist:") {
			n++
		}
	}
	return n
}

func TestMusicAdoptPrefersTaggedArtist(t *testing.T) {
	_, s, fm, lf := musicService(t)
	a := fm.artists[labArtist]
	a.Name = "Twin"
	fm.artists[labArtist] = a
	fm.artists["e0000000-0000-4000-8000-000000000002"] = metadata.Artist{MBID: "e0000000-0000-4000-8000-000000000002", Name: "Twin"}
	flacFile(t, filepath.Join(lf.Path, "Twin", "Old Days (2010)", "01.flac"), 200000, 0, "MUSICBRAINZ_ARTISTID="+labArtist, "TITLE=Song 1", "TRACKNUMBER=1")
	m := &artistTagMusic{fakeMusic: fm, searchErr: errors.New("name search must not run for a tagged artist")}
	p, err := PlanMusicAdoptFrom(context.Background(), s.Read(), m, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Folders) != 1 {
		t.Fatalf("plan: %+v", p)
	}
	c := p.Folders[0]
	if c.Match == nil || c.Match.ID != "mbid:"+labArtist || c.Status != "matched" || c.Match.Name != "Twin" {
		t.Fatalf("tagged artist: %+v", c)
	}
	if m.searches != 0 {
		t.Fatalf("tagged artist made %d name searches", m.searches)
	}
	if n := artistLookups(fm); n != 1 {
		t.Fatalf("tagged artist looked up %d times", n)
	}
}

// A duet album names two artists; one shares its name with a stranger. The
// name search runs, and the tagged one of the same-named pair is sure.
func TestMusicAdoptDuetTagPicksTheSameNamedArtist(t *testing.T) {
	const stranger, partner = "e0000000-0000-4000-8000-000000000002", "e0000000-0000-4000-8000-000000000004"
	_, s, fm, lf := musicService(t)
	fm.artists[stranger] = metadata.Artist{MBID: stranger, Name: "Lab Band"}
	fm.artists[partner] = metadata.Artist{MBID: partner, Name: "Partner"}
	for i := range 2 {
		flacFile(t, filepath.Join(lf.Path, "Lab Band", fmt.Sprintf("Duets %d (201%d)", i, i), "01.flac"), 200000, 0,
			"MUSICBRAINZ_ALBUMARTISTID="+labArtist+"; "+partner)
	}
	m := &artistTagMusic{fakeMusic: fm}
	p, err := PlanMusicAdoptFrom(context.Background(), s.Read(), m, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	c := p.Folders[0]
	if c.Status != "matched" || c.Match == nil || c.Match.ID != "mbid:"+labArtist || c.Match.Score != 1 || m.searches != 1 {
		t.Fatalf("duet: %+v, searches %d", c, m.searches)
	}
}

func TestMusicAdoptArtistTagVotes(t *testing.T) {
	const other = "e0000000-0000-4000-8000-000000000002"
	const unknown = "e0000000-0000-4000-8000-000000000003"
	// Each entry is one album folder: its file's track artist id, then "|" and its album artist id.
	for _, tc := range []struct {
		name                          string
		albums                        []string
		noTags, broken, differentName bool
		lookupErr                     error
		status                        string
		searches                      int
	}{
		{name: "untagged", albums: []string{""}, status: "matched", searches: 1},
		{name: "malformed ID", albums: []string{"invalid"}, status: "matched", searches: 1},
		{name: "unreadable tags", albums: []string{""}, broken: true, status: "matched", searches: 1},
		{name: "reading tags disabled", albums: []string{other}, noTags: true, status: "matched", searches: 1},
		{name: "one album tagged, one not", albums: []string{"", labArtist}, status: "matched"},
		{name: "track credits a guest too", albums: []string{other + "; " + labArtist, labArtist}, status: "matched"},
		{name: "two albums disagree: name search", albums: []string{labArtist, other}, status: "matched", searches: 1},
		{name: "most albums win", albums: []string{other, labArtist, labArtist}, status: "matched"},
		{name: "no id has most albums: name search", albums: []string{labArtist, labArtist, other, unknown, "|e0000000-0000-4000-8000-000000000005"}, status: "matched", searches: 1},
		{name: "unknown artist ID: name search", albums: []string{unknown}, status: "matched", searches: 1},
		{name: "album artist wins over the track's", albums: []string{other + "|" + labArtist, other + "|" + labArtist}, status: "matched"},
		{name: "Various Artists compilation does not vote", albums: []string{other + "|" + variousArtistsID, labArtist}, status: "matched"},
		{name: "only a compilation: name search", albums: []string{other + "|" + variousArtistsID}, status: "matched", searches: 1},
		{name: "metadata down", albums: []string{labArtist}, lookupErr: metadata.ErrServiceUnavailable, status: NotLookedUp},
		{name: "folder name differs", albums: []string{labArtist}, differentName: true, status: "matched"},
		{name: "eight albums read at most", albums: []string{other, other, labArtist, labArtist, labArtist, labArtist, labArtist, labArtist, other, other, other, other, other}, status: "matched"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, s, fm, lf := musicService(t)
			fm.artists[other] = metadata.Artist{MBID: other, Name: "Guest"}
			fm.err = tc.lookupErr
			if tc.noTags {
				ns := mediafiles.NamingDefaults()
				ns.MusicReadTags = false
				if err := mediafiles.PutNamingSettings(context.Background(), s, ns, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			folder := "Lab Band"
			if tc.differentName {
				folder = "Unrecognisable folder"
			}
			for i, tag := range tc.albums {
				p := filepath.Join(lf.Path, folder, fmt.Sprintf("Album %02d (20%02d)", i, i), "01.flac")
				track, album, _ := strings.Cut(tag, "|")
				if tc.broken {
					writeFile(t, p, "broken audio")
				} else {
					flacFile(t, p, 200000, 0, "MUSICBRAINZ_ARTISTID="+track, "MUSICBRAINZ_ALBUMARTISTID="+album, "TITLE=Song 1", "TRACKNUMBER=1")
				}
			}
			m := &artistTagMusic{fakeMusic: fm}
			p, err := PlanMusicAdoptFrom(context.Background(), s.Read(), m, lf.ID, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Folders) != 1 {
				t.Fatalf("plan: %+v", p)
			}
			c := p.Folders[0]
			if c.Status != tc.status || m.searches != tc.searches {
				t.Fatalf("artist: %+v, searches %d", c, m.searches)
			}
			if tc.status == "matched" && (c.Match == nil || c.Match.ID != "mbid:"+labArtist) {
				t.Fatalf("match: %+v", c)
			}
			if tc.status == "matched" && tc.searches == 0 && (c.Match.Score != 1 || artistLookups(fm) != 1) {
				t.Fatalf("tagged: score %v, %d lookups", c.Match.Score, artistLookups(fm))
			}
			if tc.lookupErr != nil && p.Warning == "" {
				t.Fatal("metadata failure lost its warning")
			}
		})
	}
}

func TestMusicAdoptArtistTagsSkipHiddenFilesAndLinks(t *testing.T) {
	_, s, fm, lf := musicService(t)
	const other = "e0000000-0000-4000-8000-000000000002"
	fm.artists[other] = metadata.Artist{MBID: other, Name: "Other artist"}
	outside := filepath.Join(t.TempDir(), "outside.flac")
	flacFile(t, outside, 400000, 0, "MUSICBRAINZ_ARTISTID="+other)
	flacFile(t, filepath.Join(lf.Path, "Lab Band", ".hidden", "hidden.flac"), 400000, 0, "MUSICBRAINZ_ARTISTID="+other)
	flacFile(t, filepath.Join(lf.Path, "Lab Band", "Old Days (2010)", "01.flac"), 200000, 0, "MUSICBRAINZ_ARTISTID="+labArtist)
	if err := os.Symlink(outside, filepath.Join(lf.Path, "Lab Band", "00-link.flac")); err != nil {
		t.Fatal(err)
	}
	m := &artistTagMusic{fakeMusic: fm}
	p, err := PlanMusicAdoptFrom(context.Background(), s.Read(), m, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Folders) != 1 || p.Folders[0].Match == nil || p.Folders[0].Match.ID != "mbid:"+labArtist || m.searches != 0 {
		t.Fatalf("plan: %+v, searches %d", p, m.searches)
	}
}
