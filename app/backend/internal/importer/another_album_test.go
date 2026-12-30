package importer

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const (
	oursRG  = "506764b9-89d4-357a-8c66-a9d0bf526fd1"
	otherRG = "11111111-89d4-357a-8c66-a9d0bf526fd1"
)

// songFile is a FLAC header that plays for ms, with Vorbis comments.
func songFile(ms int, comments ...string) []byte {
	si := make([]byte, 34)
	rate, samples := 44100, int64(ms)*441/10
	si[10], si[11], si[12] = byte(rate>>12), byte(rate>>4), byte(rate<<4)
	si[13] = byte(samples>>32) & 0x0F
	binary.BigEndian.PutUint32(si[14:18], uint32(samples))
	text := func(b []byte, s string) []byte {
		return append(binary.LittleEndian.AppendUint32(b, uint32(len(s))), s...)
	}
	vc := binary.LittleEndian.AppendUint32(text(nil, "lab"), uint32(len(comments)))
	for _, c := range comments {
		vc = text(vc, c)
	}
	out := append([]byte("fLaC\x00\x00\x00\x22"), si...)
	out = append(out, 0x84, byte(len(vc)>>16), byte(len(vc)>>8), byte(len(vc)))
	return append(append(out, vc...), make([]byte, 4096)...)
}

// namesake gives the world's tracks lengths (3, 4 and 5 minutes) and its
// artist a second album called name, left out of the library.
func (w albumWorld) namesake(t *testing.T, name string) {
	t.Helper()
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		for i, id := range w.tracks {
			if _, err := tx.Exec("UPDATE items SET length_ms = ? WHERE id = ?", (i+3)*60_000, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE parts SET source_ids = ?", `{"musicbrainz":"`+oursRG+`"}`); err != nil {
			return err
		}
		var titleID int64
		if err := tx.QueryRow("SELECT title_id FROM parts").Scan(&titleID); err != nil {
			return err
		}
		_, err := database.Insert(tx, "parts", &mediafiles.Part{TitleID: titleID, Kind: "album", Name: name, SourceIDs: map[string]string{"musicbrainz": otherRG},
			Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}}, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// song is one file of a download: its name, play length and tags.
type song struct {
	name string
	ms   int
	tags []string
}

// songWorld is an album world whose download holds these songs.
func songWorld(t *testing.T, songs []song) albumWorld {
	t.Helper()
	names := make([]string, len(songs))
	for i, s := range songs {
		names[i] = s.name
	}
	w := albumSetup(t, 1, names...)
	for _, s := range songs {
		if err := os.WriteFile(filepath.Join(w.dl, albumRel, s.name), songFile(s.ms, s.tags...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// A download that is another album of the same name is turned down before any
// track is placed; the right one, however it is named or tagged, goes in (#2773).
func TestAlbumImportAnotherAlbumSameName(t *testing.T) {
	const min = 60_000
	rg := func(id string) []string { return []string{"MUSICBRAINZ_RELEASEGROUPID=" + id} }
	cases := []struct {
		name     string
		namesake string
		songs    []song
		refused  bool
	}{
		{"other titles and lengths", "First Light", []song{{"01 - Stage Talk.flac", 2 * min, nil}, {"02 - Encore.flac", 3 * min, nil}, {"03 - Goodbye.flac", 6 * min, nil}}, true},
		{"numbers only, other lengths", "First Light", []song{{"01.flac", 2 * min, nil}, {"02.flac", 3 * min, nil}, {"03.flac", 6 * min, nil}}, true},
		{"same titles, every length off: a live recording", "First Light", []song{{"01 - Dawn.flac", 2 * min, nil}, {"02 - Glass River.flac", 3 * min, nil}, {"03 - Night Train.flac", 6 * min, nil}}, true},
		{"tagged as the other album", "First Light", []song{{"01 - Dawn.flac", 3 * min, rg(otherRG)}, {"02 - Glass River.flac", 4 * min, rg(otherRG)}, {"03 - Night Train.flac", 5 * min, rg(otherRG)}}, true},

		{"only the title track is the same", "First Light", []song{{"01 - Dawn.flac", 3 * min, nil}, {"02 - Encore.flac", 3 * min, nil}, {"03 - Goodbye.flac", 6 * min, nil}}, true},
		{"a single of the same name", "First Light", []song{{"01 - Dawn.flac", 3 * min, nil}, {"02 - B-Side.flac", 3 * min, nil}}, true},

		{"the right album", "First Light", []song{{"01 - Dawn.flac", 3*min + 4000, nil}, {"02 - Glass River.flac", 4 * min, nil}, {"03 - Night Train.flac", 5 * min, nil}}, false},
		{"right, titles in another script", "First Light", []song{{"01 - 夜明け.flac", 3 * min, nil}, {"02 - ガラスの川.flac", 4 * min, nil}, {"03 - 夜汽車.flac", 5 * min, nil}}, false},
		{"right, one track much longer", "First Light", []song{{"01 - Dawn.flac", 3 * min, nil}, {"02 - Glass River.flac", 4 * min, nil}, {"03 - Night Train.flac", 6 * min, nil}}, false},
		{"right by its tags, odd lengths", "First Light", []song{{"01 - A.flac", 2 * min, rg(oursRG)}, {"02 - B.flac", 3 * min, rg(oursRG)}, {"03 - C.flac", 6 * min, rg(oursRG)}}, false},
		{"right titles, two lengths off", "First Light", []song{{"01 - Dawn.flac", 2 * min, nil}, {"02 - Glass River.flac", 3 * min, nil}, {"03 - Night Train.flac", 5 * min, nil}}, false},
		{"tagged with an id no album has", "First Light", []song{{"01 - Dawn.flac", 3 * min, rg("22222222-89d4-357a-8c66-a9d0bf526fd1")}, {"02 - Glass River.flac", 4 * min, nil}, {"03 - Night Train.flac", 5 * min, nil}}, false},
		{"lengths not known", "First Light", []song{{"01 - X.flac", 0, nil}, {"02 - Y.flac", 0, nil}, {"03 - Z.flac", 0, nil}}, false},
		{"no other album of that name", "Second Light", []song{{"01 - X.flac", 2 * min, nil}, {"02 - Y.flac", 3 * min, nil}, {"03 - Z.flac", 6 * min, nil}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := songWorld(t, c.songs)
			w.namesake(t, c.namesake)
			if c.refused && len(c.songs) == len(w.slots) {
				w.wholeAlbumRefused(t, "another album with the same name")
				return
			}
			imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			for i := range w.slots {
				if st := w.state(t, i); (st == mediafiles.SlotInLibrary) == c.refused {
					t.Fatalf("track %d: %s (%+v)", i+1, st, imp.Plan)
				}
			}
		})
	}
}

// The wrong album never takes the place of a good copy, also not when it is
// the better format (#2773).
func TestAlbumImportAnotherAlbumKeepsTheCopies(t *testing.T) {
	w := songWorld(t, []song{{"01.flac", 120_000, nil}, {"02.flac", 180_000, nil}, {"03.flac", 360_000, nil}})
	w.namesake(t, "First Light")
	w.haveTracks(t, "mp3", "Lab Band - First Light (2020) [MP3 320]")
	if _, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System); err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"Dawn", "Glass River", "Night Train"} {
		if f := filepath.Join(w.lib, "Lab Band", "First Light (2020)", fmt.Sprintf("%02d - %s.mp3", i+1, n)); !exists(f) {
			t.Errorf("%s is gone", f)
		}
	}
	var n int
	_ = w.s.Read().QueryRow("SELECT count(*) FROM files WHERE state = 'present' AND relative_path LIKE '%.mp3'").Scan(&n)
	if n != 3 {
		t.Errorf("%d of 3 copies still in the library", n)
	}
	var why string
	_ = w.s.Read().QueryRow("SELECT COALESCE(json_extract(verdict, '$.turned_down_reason'), '') FROM releases WHERE id = ?", w.relID).Scan(&why)
	if !strings.Contains(why, "another album with the same name") {
		t.Errorf("turned down saying %q", why)
	}
}

// Only one track is asked for: the whole download still tells it is another album.
func TestAlbumImportAnotherAlbumOneTrackAsked(t *testing.T) {
	w := songWorld(t, []song{{"01 - Dawn.flac", 180_000, nil}, {"02 - Encore.flac", 180_000, nil}, {"03 - Goodbye.flac", 360_000, nil}})
	w.namesake(t, "First Light")
	mapExec(t, w.s, fmt.Sprintf("UPDATE downloads SET slot_ids = '[%d]'", w.slots[0]))
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if st := w.state(t, 0); st != mediafiles.SlotRejected {
		t.Fatalf("track 1: %s (%+v)", st, imp.Plan)
	}
}

// An album MusicBrainz merged into this one is no namesake: files tagged
// before the merge still go in.
func TestAlbumImportMergedAlbumIsNoNamesake(t *testing.T) {
	rg := []string{"MUSICBRAINZ_RELEASEGROUPID=" + otherRG}
	w := songWorld(t, []song{{"01 - Dawn.flac", 180_000, rg}, {"02 - Glass River.flac", 240_000, rg}, {"03 - Night Train.flac", 300_000, rg}})
	w.namesake(t, "First Light")
	mapExec(t, w.s, "UPDATE parts SET dropped_at = '2026-01-01T00:00:00Z' WHERE source_ids LIKE '%"+otherRG+"%'")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for i := range w.slots {
		if st := w.state(t, i); st != mediafiles.SlotInLibrary {
			t.Fatalf("track %d: %s (%+v)", i+1, st, imp.Plan)
		}
	}
}

// One odd file never speaks for a whole album: only its track has a known length.
func TestAlbumImportAnotherAlbumOneLengthKnown(t *testing.T) {
	w := songWorld(t, []song{{"01 - Daybreak.flac", 210_000, nil}, {"02 - Glass River.flac", 240_000, nil}, {"03 - Night Train.flac", 300_000, nil}})
	w.namesake(t, "First Light")
	mapExec(t, w.s, "UPDATE items SET length_ms = NULL WHERE id != ?", w.tracks[0])
	w.allPlaced(t)
}

// A title written shorter or with "&" is still the track's title.
func TestAlbumImportAnotherAlbumTitleSpelling(t *testing.T) {
	w := songWorld(t, []song{{"01 - Dawn & Dusk.flac", 210_000, nil}, {"02 - Glass River.flac", 270_000, nil}, {"03 - Night Train.flac", 300_000, nil}})
	w.namesake(t, "First Light")
	mapExec(t, w.s, "UPDATE items SET name = 'Dawn and Dusk' WHERE id = ?", w.tracks[0])
	mapExec(t, w.s, "UPDATE items SET name = 'Glass River (English version)' WHERE id = ?", w.tracks[1])
	w.allPlaced(t)
}

// Two discs with the same track numbers are each compared with their own disc.
func TestAlbumImportAnotherAlbumTwoDiscs(t *testing.T) {
	names := []string{"CD1/01.flac", "CD1/02.flac", "CD2/01.flac", "CD2/02.flac"}
	world := func(ms ...int) albumWorld {
		w := albumSetup(t, 2, names...)
		for i, n := range names {
			if err := os.WriteFile(filepath.Join(w.dl, albumRel, filepath.FromSlash(n)), songFile(ms[i]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		w.namesake(t, "First Light") // 3, 4, 5 and 6 minutes
		return w
	}
	world(180_000, 240_000, 300_000, 360_000).allPlaced(t)
	world(300_000, 360_000, 180_000, 240_000).wholeAlbumRefused(t, "another album with the same name")
}

// Files still being copied play short; they wait and say nothing about the album.
func TestAlbumImportAnotherAlbumStillCopying(t *testing.T) {
	w := songWorld(t, []song{{"01.flac", 180_000, nil}, {"02.flac", 60_000, nil}, {"03.flac", 60_000, nil}})
	w.namesake(t, "First Light")
	mapExec(t, w.s, "UPDATE downloads SET files_seen = json_set(files_seen, '$[1].size', 900000, '$[2].size', 900000)")
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if st := w.state(t, 0); st != mediafiles.SlotInLibrary {
		t.Fatalf("track 1: %s (%+v)", st, imp.Plan)
	}
	for i := 1; i < 3; i++ {
		if st := w.state(t, i); st == mediafiles.SlotRejected || st == mediafiles.SlotInLibrary {
			t.Fatalf("track %d: %s, want it to wait (%+v)", i+1, st, imp.Plan)
		}
	}
}

// The files that are here tell it is another album, also while most are not here yet.
func TestAlbumImportAnotherAlbumMostNotHereYet(t *testing.T) {
	w := songWorld(t, []song{{"01.flac", 60_000, nil}, {"02.flac", 60_000, nil}, {"03.flac", 60_000, nil}})
	w.namesake(t, "First Light")
	for _, n := range []string{"02.flac", "03.flac"} {
		if err := os.Remove(filepath.Join(w.dl, albumRel, n)); err != nil {
			t.Fatal(err)
		}
	}
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if st := w.state(t, 0); st == mediafiles.SlotInLibrary {
		t.Fatalf("track 1 was placed (%+v)", imp.Plan)
	}
}

// allPlaced imports the download and checks that every track is in the library.
func (w albumWorld) allPlaced(t *testing.T) {
	t.Helper()
	imp, err := (&Importer{Store: w.s}).Import(context.Background(), w.dlID, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	for i := range w.slots {
		if st := w.state(t, i); st != mediafiles.SlotInLibrary {
			t.Fatalf("track %d: %s (%+v)", i+1, st, imp.Plan)
		}
	}
}
