package sources

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// TestTrackFiles_IgnoreExtras checks that log, cue, playlist, cover and text files are not counted as tracks.
func TestTrackFiles_IgnoreExtras(t *testing.T) {
	names := []string{"01 Song.flac", "02 Song.flac", "Album.log", "Album.cue", "Album.m3u", "folder.jpg", "back.PNG", "info.nfo", "notes.txt."}
	if n := trackFiles(names, 99, 5); n != 2 {
		t.Fatalf("file list: %d tracks, want 2", n)
	}
	for _, c := range [][3]int{{12, 0, 12}, {12, 2, 10}, {1, 3, 0}} {
		if n := trackFiles(nil, c[0], c[1]); n != c[2] {
			t.Errorf("count %d less %d: %d, want %d", c[0], c[1], n, c[2])
		}
	}
}

// TestAlbumTrackCount_UsenetCountNotTrusted checks that a Newznab "files" count does not refuse a usenet album, since it is not the release's file count there, while a Torznab count and a real file list still do.
func TestAlbumTrackCount_UsenetCountNotTrusted(t *testing.T) {
	set := albumSet{ti: mediafiles.Title{Name: "Velvet Cartography"}, part: mediafiles.Part{ID: 1, Name: lta},
		albums: []mediafiles.AlbumRef{{PartID: 1, Name: lta, Year: 2019}}}
	for range 10 {
		set.tracks = append(set.tracks, trackSlot{disc: 1})
	}
	name := "Velvet Cartography - Low Tide Atlas (2019) [FLAC]"
	five := []string{"01.flac", "02.flac", "03.flac", "04.flac", "05.flac"}
	for _, c := range []struct {
		protocol string
		list     []string
		refused  bool
	}{{"usenet", nil, false}, {"torrent", nil, true}, {"usenet", five, true}} {
		rel := mediafiles.ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{Music: true}), Protocol: c.protocol, Files: c.list}
		var ss mediafiles.SlotSet
		set.lines(&ss, rel, 5, musicRules{}, func(int64) []string { return nil })
		refused := slices.ContainsFunc(ss.MatchReasons, func(r mediafiles.Reason) bool { return r.Rule == "track_count" && r.Effect == "fail" })
		if refused != c.refused {
			t.Errorf("%s, file list %v, 5 files for 10 tracks: refused %v, want %v (%+v)", c.protocol, c.list, refused, c.refused, ss.MatchReasons)
		}
	}
}

// TestAlbumExtraFiles_Setting checks that with album_extra_files on, a bare file count padded with extras no longer passes for the whole album.
func TestAlbumExtraFiles_Setting(t *testing.T) {
	name := "Velvet Cartography - Low Tide Atlas (2019) [FLAC] [CD]"
	ms := &musicServer{answer: func(url.Values) []string { return []string{name + "#6"} }}
	f := seedArtist(t, ms.start(t))
	j := f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
	if j.State != "done" || hasCode(relByName(t, f.fixture, name), "match.track_count") {
		t.Fatalf("6 files for 5 tracks refused without the setting: %v", reasonCodes(relByName(t, f.fixture, name)))
	}
	ms2 := &musicServer{answer: ms.answer}
	f = seedArtist(t, ms2.start(t))
	exec(t, f.fixture, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('what_to_pick', 'album_extra_files', '3', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')`)
	_ = f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
	if r := relByName(t, f.fixture, name); !hasCode(r, "match.track_count") {
		t.Fatalf("3 extras allowed, 6 files for 5 tracks passed: %v", reasonCodes(r))
	}
}

// TestChooseAlbum_MixNeedsConfirm checks that a hand choice that would leave tracks with different copies needs the person to confirm, and the refusal names the tracks left out.
func TestChooseAlbum_MixNeedsConfirm(t *testing.T) {
	ms := &musicServer{answer: func(url.Values) []string { return []string{flac} }}
	f := seedArtist(t, ms.start(t))
	sr := &Searcher{Store: f.s}
	f.albumJob(t, sr, lta, map[string]any{"choose": false, "by_hand": true})
	r := relByName(t, f.fixture, flac)
	var err error
	err = f.s.Write(context.Background(), func(tx *sql.Tx) error {
		name := "Velvet Cartography - Low Tide Atlas (2019) [FLAC 24-96]"
		fl := &mediafiles.File{SlotIDs: []int64{f.slots[ltaTracks[0]]}, VersionID: f.verID, RelativePath: "1-1.flac", Size: 1, AddedAt: time.Now(),
			Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &name, Origin: "imported", PlacedBy: "copy", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET state = 'better_wanted', file_id = ? WHERE id = ?", fl.ID, f.slots[ltaTracks[0]])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = sr.Choose(context.Background(), r.ID, 0, false, domain.System)
	var nf *NeedsForceError
	if !errors.As(err, &nf) || !strings.Contains(err.Error(), "mix") || !strings.Contains(err.Error(), "already has a copy as good") {
		t.Fatalf("mixed album not refused: %v", err)
	}
	if st := f.state(t, ltaTracks[1]); st == mediafiles.SlotChosen {
		t.Fatal("chosen without confirming")
	}
	ch, err := sr.Choose(context.Background(), r.ID, 0, true, domain.System)
	if err != nil || len(ch.SlotIDs) != 4 || !ch.Forced {
		t.Fatalf("confirmed: %+v %v", ch, err)
	}
}

// TestOneFileHoldsAlbum checks that one audio file for an album of several tracks counts as a single image, whatever the name says (issue 2043), and that ordinary albums and one-track releases do not.
func TestOneFileHoldsAlbum(t *testing.T) {
	set := albumSet{}
	for range 12 {
		set.tracks = append(set.tracks, trackSlot{disc: 1})
	}
	for _, c := range []struct {
		name     string
		protocol string
		list     []string
		count    int
		want     bool
	}{
		{"file list, one flac and a cue", "usenet", []string{"Toxicity.flac", "Toxicity.cue", "cover.jpg"}, 0, true},
		{"file list, twelve flacs", "usenet", []string{"01.flac", "02.flac", "03.flac", "04.flac"}, 0, false},
		{"usenet count of one", "usenet", nil, 1, true},
		{"usenet count of five (not trusted)", "usenet", nil, 5, false},
		{"torrent count of one", "torrent", nil, 1, true},
		{"nothing known", "usenet", nil, 0, false},
	} {
		rel := mediafiles.ReleaseFacts{Protocol: c.protocol, Files: c.list,
			Parse: releasename.Parse("System.Of.A.Down-Toxicity-LP-US-24BIT-FLAC-2001-REETKEVER", releasename.Hints{Music: true})}
		if got := set.oneFileHoldsAlbum(rel, c.count, musicRules{}); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	short := albumSet{tracks: []trackSlot{{disc: 1}}}
	if short.oneFileHoldsAlbum(mediafiles.ReleaseFacts{Protocol: "torrent", Files: []string{"a.flac"}}, 0, musicRules{}) {
		t.Error("a one-track release is not an image")
	}
}

// TestAlbumSearch_OneFileTurnedDown checks the whole path of issue 2043: a release listed with one file for a five-track album is marked a single image and the default never rule turns it down, while the same name with a file per track is taken.
func TestAlbumSearch_OneFileTurnedDown(t *testing.T) {
	name := "Velvet Cartography - Low Tide Atlas (2019) [FLAC] [Vinyl] [24bit]"
	for _, c := range []struct {
		files string
		never bool
	}{{"#1", true}, {"#5", false}} {
		ms := &musicServer{answer: func(url.Values) []string { return []string{name + c.files} }}
		f := seedArtist(t, ms.start(t))
		_ = f.albumJob(t, &Searcher{Store: f.s}, lta, nil)
		if r := relByName(t, f.fixture, name); hasCode(r, "hard.never:single_image") != c.never {
			t.Errorf("%s files: never rule %v, want %v: %v", c.files, !c.never, c.never, reasonCodes(r))
		}
	}
}
