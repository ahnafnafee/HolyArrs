package library

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

const relOther = rgMid + "-other"

var ownedSongs = []string{"Dawn", "Rain", "Hill Road", "Last Call"}

// takeTracks is a Pressing's track list, with recordings of its own.
func takeTracks(take string, songs ...string) []metadata.Track {
	out := []metadata.Track{}
	for i, s := range songs {
		out = append(out, metadata.Track{ID: take + " track " + s, RecordingID: take + " take " + s, Disc: 1, Number: i + 1, Position: i + 1, Name: s, LengthMS: 200000})
	}
	return out
}

// ownedAlbum is the album with a file for each of its four songs, and another
// edition with these songs in new recordings.
func ownedAlbum(t *testing.T, other ...string) (*Service, *database.Store, *fakeMusic, int64, string) {
	t.Helper()
	svc, s, fm, lf := musicService(t)
	usual := metadata.Pressing{MBID: rgMid + "-usual", Name: "Middle", Status: "official", Date: "2018", Formats: []string{"CD"}, Tracks: takeTracks("old", ownedSongs...)}
	again, edition := usual, usual
	again.MBID, again.Country = rgMid+"-again", "GB"
	edition.MBID, edition.Country, edition.Tracks = relOther, "XW", takeTracks("new", other...)
	fm.pressings[rgMid] = []metadata.Pressing{usual, again, edition}
	for i, name := range ownedSongs {
		writeFile(t, filepath.Join(lf.Path, "Lab Band", "Middle (2018)", fmt.Sprintf("%02d - %s.mp3", i+1, name)), "audio "+name)
	}
	id, _, err := svc.AddArtist(context.Background(), "mbid:"+labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import", Adopt: &MusicAdoption{FolderName: "Lab Band"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	refreshAndScan(t, svc, id)
	if got := songFiles(t, s); got != "Dawn: 01 - Dawn | Rain: 02 - Rain | Hill Road: 03 - Hill Road | Last Call: 04 - Last Call" {
		t.Fatalf("set up wrong, so the test proves nothing: %s", got)
	}
	return svc, s, fm, id, lf.Path
}

func refreshAndScan(t *testing.T, svc *Service, id int64) {
	t.Helper()
	if _, err := svc.RefreshArtist(context.Background(), id, domain.System, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(context.Background(), id, domain.System); err != nil {
		t.Fatal(err)
	}
}

// songFiles is the album's track list with the file of each track.
func songFiles(t *testing.T, s *database.Store) string {
	t.Helper()
	return raceString(t, s, `SELECT group_concat(x, ' | ') FROM (SELECT i.name || ': ' || coalesce(replace(replace(f.relative_path, 'Lab Band/Middle (2018)/', ''), '.mp3', ''), '-') AS x
		FROM items i JOIN parts p ON p.id = i.part_id JOIN slots s ON s.item_id = i.id LEFT JOIN files f ON f.id = s.file_id
		WHERE i.dropped_at IS NULL AND json_extract(p.source_ids, '$.musicbrainz') = '`+rgMid+`' ORDER BY json_extract(i.numbers, '$.track'))`)
}

func TestAnotherEditionKeepsFilesOnTheirSongs(t *testing.T) {
	usual := []string{"Lab Band/Middle (2018)/01 - Dawn.mp3", "Lab Band/Middle (2018)/02 - Rain.mp3", "Lab Band/Middle (2018)/03 - Hill Road.mp3", "Lab Band/Middle (2018)/04 - Last Call.mp3"}
	for _, c := range []struct {
		name  string
		songs []string
		want  string
		gone  int // the file, by number, that goes when a person switches
	}{
		{"a bonus song in the middle", []string{"Dawn", "Quiet Sea", "Rain", "Hill Road", "Last Call"},
			"Dawn: 01 - Dawn | Quiet Sea: - | Rain: 02 - Rain | Hill Road: 03 - Hill Road | Last Call: 04 - Last Call", 0},
		{"a song less", []string{"Dawn", "Hill Road", "Last Call"}, "Dawn: 01 - Dawn | Hill Road: 03 - Hill Road | Last Call: 04 - Last Call", 0},
		{"the last song less", []string{"Dawn", "Rain", "Hill Road"}, "Dawn: 01 - Dawn | Rain: 02 - Rain | Hill Road: 03 - Hill Road", 4},
		{"a bonus song and a longer title", []string{"Dawn", "Quiet Sea", "Rain", "Hill Road at Night", "Last Call"},
			"Dawn: 01 - Dawn | Quiet Sea: - | Rain: 02 - Rain | Hill Road at Night: - | Last Call: 04 - Last Call", 0},
	} {
		for _, way := range []string{"by hand", "by hand, delete at once", "refresh"} {
			t.Run(c.name+", "+way, func(t *testing.T) {
				svc, s, fm, id, root := ownedAlbum(t, c.songs...)
				if way == "refresh" {
					// The source gives the chosen edition another track list.
					for i := range 2 {
						fm.pressings[rgMid][i].Tracks = takeTracks("new", c.songs...)
					}
					refreshAndScan(t, svc, id)
				} else {
					if way != "by hand" {
						deleteAtOnce(t, s)
					}
					choose(t, svc, s, relOther)
				}
				for range 2 {
					if got := songFiles(t, s); got != c.want {
						t.Errorf("tracks: %s", got)
					}
					refreshAndScan(t, svc, id)
				}
				got := filesUnder(t, root)
				for i, f := range usual {
					stays := i+1 != c.gone || way == "refresh"
					if stays != slices.Contains(got, f) {
						t.Errorf("%s stays %v, files on disk: %q", f, !stays, got)
					}
				}
			})
		}
	}
}

func deleteAtOnce(t *testing.T, s *database.Store) {
	t.Helper()
	rules, err := importer.ReadFileRules(context.Background(), s.Read())
	if err != nil {
		t.Fatal(err)
	}
	rules.DeleteAtOnce = true
	if err := importer.SaveFileRules(context.Background(), s, rules, domain.System); err != nil {
		t.Fatal(err)
	}
}

// choose picks an edition by hand.
func choose(t *testing.T, svc *Service, s *database.Store, mbid string) {
	t.Helper()
	var part, edition int64
	if err := s.Read().QueryRow("SELECT part_id, id FROM pressings WHERE mbid = ?", mbid).Scan(&part, &edition); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetAlbum(context.Background(), part, nil, edition, domain.System); err != nil {
		t.Fatal(err)
	}
}

// untitled gives the tracks titles that match nothing, so a switch to them
// goes by number alone. A refresh with the real titles leaves an album as it
// was before titles counted: files on the wrong songs.
func untitled(tracks []metadata.Track) []metadata.Track {
	out := slices.Clone(tracks)
	for i := range out {
		out[i].Name = fmt.Sprintf("Untold %d", i)
	}
	return out
}

func TestGoingBackKeepsEveryFileOfMixedUpSongs(t *testing.T) {
	for _, atOnce := range []bool{false, true} {
		t.Run(fmt.Sprintf("delete at once %v", atOnce), func(t *testing.T) {
			svc, s, fm, id, root := ownedAlbum(t, "Dawn", "Quiet Sea", "Rain", "Hill Road", "Last Call")
			if atOnce {
				deleteAtOnce(t, s)
			}
			files := filesUnder(t, root)
			real := fm.pressings[rgMid][2].Tracks
			fm.pressings[rgMid][2].Tracks = untitled(real)
			refreshAndScan(t, svc, id)
			choose(t, svc, s, relOther)
			fm.pressings[rgMid][2].Tracks = real
			refreshAndScan(t, svc, id)
			if got := songFiles(t, s); got != "Dawn: 01 - Dawn | Quiet Sea: 02 - Rain | Rain: 03 - Hill Road | Hill Road: 04 - Last Call | Last Call: -" {
				t.Fatalf("not mixed up, so the test proves nothing: %s", got)
			}
			for _, to := range []string{rgMid + "-usual", relOther, rgMid + "-again"} {
				choose(t, svc, s, to)
				refreshAndScan(t, svc, id)
				if got := filesUnder(t, root); !slices.Equal(got, files) {
					t.Fatalf("after %s: %q", to, got)
				}
			}
		})
	}
}

// Made-up albums go through three editions by hand, half of them from files
// on the wrong songs. At each step a file may only go when the numbers alone
// would let it go too.
func TestSwitchesInARowLetNoOtherFileGo(t *testing.T) {
	ctx, r := context.Background(), rand.New(rand.NewSource(11))
	svc, s, fm, lf := musicService(t)
	words := strings.Fields("Dawn Rain River Stone Garden Window Silver Hollow Lantern Harbor Intro Intro Intro")
	edition := func(take string, songs []string) []metadata.Track {
		out := takeTracks(take, songs...)
		for i := range out {
			out[i].ID, out[i].RecordingID = fmt.Sprint(take, " track ", i), fmt.Sprint(take, " take ", i)
		}
		return out
	}
	change := func(songs []string) []string {
		out := slices.Clone(songs)
		for range 1 + r.Intn(3) {
			at := r.Intn(len(out))
			switch r.Intn(5) {
			case 0, 1:
				out = slices.Insert(out, at, words[r.Intn(len(words))]+" "+words[r.Intn(len(words))])
			case 2:
				if len(out) > 3 {
					out = slices.Delete(out, at, at+1)
				}
			case 3:
				out[at] += " at Night"
			case 4:
				out[0], out[at] = out[at], out[0]
			}
		}
		return out
	}
	artist := fm.artists[labArtist]
	artist.Albums = nil
	groups, real := []string{}, map[string][]metadata.Track{}
	for n := range 20 {
		g, name := fmt.Sprintf("30000000-0000-0000-0000-0000000000%02d", n), fmt.Sprintf("Record %d", n)
		groups = append(groups, g)
		artist.Albums = append(artist.Albums, metadata.Album{MBID: g, Name: name, PrimaryType: "album", ReleaseDate: "2018"})
		songs := []string{}
		for i := range 4 + r.Intn(5) {
			songs = append(songs, words[r.Intn(len(words))])
			writeFile(t, filepath.Join(lf.Path, "Lab Band", name+" (2018)", fmt.Sprintf("%02d - %s.mp3", i+1, songs[i])), fmt.Sprint("audio ", n, i))
		}
		for e := range 4 {
			list := edition(fmt.Sprint(n, "/", e), songs)
			if e > 0 {
				list = edition(fmt.Sprint(n, "/", e), change(songs))
			}
			if e == 1 && n%2 == 0 {
				real[g] = list
				list = untitled(list)
			}
			fm.pressings[g] = append(fm.pressings[g], metadata.Pressing{MBID: fmt.Sprint(g, "-", e), Name: name, Status: "official", Country: "XW", Date: "2018", Formats: []string{"CD"}, Tracks: list})
		}
	}
	fm.artists[labArtist] = artist
	id, _, err := svc.AddArtist(ctx, "mbid:"+labArtist, ArtistAddOptions{LibraryFolderID: lf.ID, WhyAdded: "import", Adopt: &MusicAdoption{FolderName: "Lab Band"}}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	refreshAndScan(t, svc, id)
	for _, g := range groups {
		choose(t, svc, s, g+"-0")
	}
	refreshAndScan(t, svc, id)

	// onRows is the file on disk of each track row of an album.
	onRows := func(part int64) map[int64]string {
		rows, err := s.Read().Query("SELECT i.id, f.relative_path FROM items i JOIN slots s ON s.item_id = i.id JOIN files f ON f.id = s.file_id WHERE i.part_id = ? AND f.state = 'present'", part)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[int64]string{}
		for rows.Next() {
			var item int64
			var path string
			if err := rows.Scan(&item, &path); err != nil {
				t.Fatal(err)
			}
			out[item] = path
		}
		return out
	}
	went, stayed := 0, 0
	for step, order := range [][]int{{1, 1}, {0, 2}, {1, 3}} {
		for n, g := range groups {
			mbid := fmt.Sprint(g, "-", order[n/2%2])
			var part int64
			var pr domain.AlbumPressing
			if err := s.Read().QueryRow("SELECT part_id, id FROM pressings WHERE mbid = ?", mbid).Scan(&part, &pr.ID); err != nil {
				t.Fatal(err)
			}
			if err := database.Get(ctx, s.Read(), "pressings", pr.ID, &pr); err != nil {
				t.Fatal(err)
			}
			items, err := database.Select[mediafiles.Item](ctx, s.Read(), "items", "part_id = ? AND kind = 'track' ORDER BY id", part)
			if err != nil {
				t.Fatal(err)
			}
			before := onRows(part)
			choose(t, svc, s, mbid)
			after, disk := onRows(part), filesUnder(t, lf.Path)
			kept := map[int64]bool{}
			for _, it := range matchOldWay(items, pr.Tracks) {
				if it != nil {
					kept[it.ID] = true
				}
			}
			for item, path := range before {
				_, still := slices.BinarySearch(disk, path)
				if kept[item] && (!still || after[item] != path) {
					t.Fatalf("step %d, album %d: %s went, the numbers keep it", step, n, path)
				}
				if !still {
					went++
				}
				if raceString(t, s, fmt.Sprintf("SELECT count(*) FROM items WHERE id = %d AND dropped_at IS NOT NULL", item)) == "1" {
					stayed++
				}
			}
		}
		if step == 0 {
			for g, list := range real {
				fm.pressings[g][1].Tracks = list
			}
			refreshAndScan(t, svc, id)
		}
	}
	if went == 0 || stayed == 0 {
		t.Fatalf("%d files went and %d stayed without a track, so the test proves nothing", went, stayed)
	}
	t.Logf("%d files went, %d stayed without a track", went, stayed)
}
