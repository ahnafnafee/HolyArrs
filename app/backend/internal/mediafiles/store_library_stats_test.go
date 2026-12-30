package mediafiles

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// statsFile adds a title of kind with one main file per entry of infos
// (size 100 each) and returns the title id.
func statsFile(t *testing.T, s *database.Store, kind, name string, quality Quality, infos ...map[string]any) int64 {
	t.Helper()
	var id int64
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var rulesID int64
		if err := tx.QueryRow("SELECT id FROM pick_rules ORDER BY id LIMIT 1").Scan(&rulesID); err != nil {
			rules := &PickRules{Name: "rules", Kinds: []string{"movie"}, Revision: 1, Body: PickRulesBody{}}
			if rulesID, err = database.Insert(tx, "pick_rules", rules, database.System); err != nil {
				return err
			}
		}
		folder := &LibraryFolder{Path: t.TempDir(), Kind: map[string]string{"artist": "music"}[kind], Label: name, Health: "ok", SameDiskAs: []int64{}}
		if folder.Kind == "" {
			folder.Kind = kind
		}
		folderID, err := database.Insert(tx, "library_folders", folder, database.System)
		if err != nil {
			return err
		}
		title := Title{Kind: kind, Name: name, SortName: name, Aliases: []string{}, SourceIDs: map[string]string{}, MetadataSource: "local", NewPartsPolicy: "all",
			ReleaseGate: "released", GateDriver: "none", WhyAdded: "by_hand", Artwork: []string{}, State: "active", Status: "released", MusicTypes: []string{}}
		if _, err := database.Insert(tx, "titles", &title, database.System); err != nil {
			return err
		}
		id = title.ID
		version := Version{TitleID: title.ID, Label: "Main", PickRulesID: rulesID, LibraryFolderID: folderID, FolderName: name, KeepUpToDate: true, IsMain: true, AudioLanguages: []string{}}
		if _, err := database.Insert(tx, "versions", &version, database.System); err != nil {
			return err
		}
		for i, info := range infos {
			f := File{VersionID: version.ID, SlotIDs: []int64{}, RelativePath: name + strconv.Itoa(i), Size: 100, AddedAt: time.Now().UTC(), Quality: quality,
				Languages: []string{}, MediaInfo: info, Origin: "imported", PlacedBy: "move", Role: "main", State: "present"}
			if _, err := database.Insert(tx, "files", &f, database.System); err != nil {
				return err
			}
			if kind == "artist" {
				continue
			}
			itemKind := map[string]string{"show": "episode"}[kind]
			if itemKind == "" {
				itemKind = kind
			}
			item := &Item{TitleID: title.ID, Kind: itemKind, KeepUpToDate: true, Numbers: Numbers{}, SourceIDs: map[string]string{}}
			if _, err := database.Insert(tx, "items", item, database.System); err != nil {
				return err
			}
			slot := &Slot{ItemID: item.ID, VersionID: version.ID, State: SlotInLibrary, FileID: &f.ID}
			if _, err := database.Insert(tx, "slots", slot, database.System); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func bucket(t *testing.T, k LibraryKindStats, fact, value string) LibraryStatBucket {
	t.Helper()
	for _, b := range k.Facts[fact] {
		if b.Value == value {
			return b
		}
	}
	t.Fatalf("%s has no %s %q: %+v", k.Kind, fact, value, k.Facts[fact])
	return LibraryStatBucket{}
}

func kindOf(t *testing.T, st LibraryStats, kind string) LibraryKindStats {
	t.Helper()
	for _, k := range st.Kinds {
		if k.Kind == kind {
			return k
		}
	}
	t.Fatalf("no kind %s in %+v", kind, st.Kinds)
	return LibraryKindStats{}
}

func TestLibraryStatsCountsFilesByFact(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	hevc4k := map[string]any{"inspection_status": "complete", "container": "matroska", "video_codec": "hevc", "resolution": "2160p", "hdr": "DV+HDR10", "audio_codec": "truehd", "audio_channels": "7.1"}
	h264 := map[string]any{"inspection_status": "partial", "container": "mp4", "video_codec": "h264", "resolution": "1080p", "audio_codec": "aac", "audio_channels": "2.0"}
	statsFile(t, s, "movie", "Dune", Quality{}, hevc4k)
	statsFile(t, s, "movie", "Heat", Quality{}, h264)
	statsFile(t, s, "movie", "New", Quality{}, map[string]any{})
	// A crafted header: raw text must never come back.
	statsFile(t, s, "movie", "Odd", Quality{}, map[string]any{"inspection_status": "complete", "container": "<script>x</script>", "video_codec": "evil", "resolution": "9999p", "hdr": "LOUD", "audio_codec": "zz", "audio_channels": "64.4"})
	statsFile(t, s, "movie", "Broken", Quality{}, map[string]any{"inspection_status": "error"})
	// an AVI or M2TS file is fine, only not a kind HolyArrs reads.
	statsFile(t, s, "movie", "Avi", Quality{}, map[string]any{"inspection_status": "unsupported"})
	statsFile(t, s, "show", "Severance", Quality{}, h264, h264, hevc4k)
	statsFile(t, s, "artist", "Bjork", Quality{Source: "flac"}, map[string]any{}, map[string]any{})

	st, err := LibraryStatsOf(context.Background(), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	movies := kindOf(t, st, "movies")
	if movies.Titles != 6 || movies.Files != 6 || movies.Bytes != 600 {
		t.Fatalf("movies %+v", movies)
	}
	if b := bucket(t, movies, "video_codec", "hevc"); b.Titles != 1 || b.Files != 1 || b.Bytes != 100 {
		t.Fatalf("hevc %+v", b)
	}
	if b := bucket(t, movies, "video_codec", "unchecked"); b.Files != 1 {
		t.Fatalf("unchecked %+v", b)
	}
	if b := bucket(t, movies, "video_codec", "unknown"); b.Files != 1 {
		t.Fatalf("unknown %+v", b)
	}
	if b := bucket(t, movies, "container", "unsupported"); b.Files != 1 {
		t.Fatalf("unsupported %+v", b)
	}
	for _, fact := range []string{"video_codec", "resolution", "hdr", "container", "audio_codec", "audio_channels"} {
		if b := bucket(t, movies, fact, "other"); b.Files != 1 {
			t.Fatalf("%s other %+v", fact, b)
		}
		for _, b := range movies.Facts[fact] {
			if !statValue.MatchString(b.Value) {
				t.Fatalf("%s value %q is not a bucket name", fact, b.Value)
			}
		}
	}
	bucket(t, movies, "hdr", "dv+hdr10")
	bucket(t, movies, "hdr", "sdr")
	bucket(t, movies, "resolution", "2160p")
	bucket(t, movies, "container", "matroska")
	bucket(t, movies, "audio_channels", "7.1")

	shows := kindOf(t, st, "shows")
	if shows.Titles != 1 || shows.Files != 3 || shows.Bytes != 300 {
		t.Fatalf("shows %+v", shows)
	}
	if b := bucket(t, shows, "video_codec", "h264"); b.Titles != 1 || b.Files != 2 || b.Bytes != 200 {
		t.Fatalf("show h264 %+v", b)
	}

	music := kindOf(t, st, "music")
	if music.Files != 2 || music.Titles != 1 {
		t.Fatalf("music %+v", music)
	}
	if _, ok := music.Facts["video_codec"]; ok {
		t.Fatalf("music has video facts: %+v", music.Facts)
	}
	if b := bucket(t, music, "container", "flac"); b.Files != 2 {
		t.Fatalf("music container %+v", b)
	}
	if b := bucket(t, music, "audio_codec", "flac"); b.Files != 2 {
		t.Fatalf("music codec %+v", b)
	}
}

func TestLibraryStatsOnlyShownKinds(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	st, err := LibraryStatsOf(context.Background(), s, func(kind string) bool { return kind == "show" })
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Kinds) != 1 || st.Kinds[0].Kind != "shows" || st.Kinds[0].Files != 0 {
		t.Fatalf("kinds %+v", st.Kinds)
	}
	if st.Kinds[0].Facts["video_codec"] == nil {
		t.Fatalf("an empty kind still lists its facts: %+v", st.Kinds[0])
	}
}

// A 10,000-title Library (6,000 movies, 3,500 shows of 6 episodes and 500
// artists of 6 tracks, each video file with its own media facts as the
// inspector writes them) answers in under a second. The best of three runs
// counts, so a busy machine does not fail it.
func TestLibraryStatsBigLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("big library")
	}
	s, _ := openTest(t, database.Options{})
	statsFile(t, s, "movie", "Seed", Quality{}, map[string]any{})
	info := `{"inspection_status":"complete","container":"matroska","video_codec":"hevc","resolution":"1080p","width":1920,"height":1080,
		"runtime_seconds":2700,"audio_codec":"eac3","audio_channels":"5.1","audio_languages":["en"],"audio_tracks":1,"audio_unknown":false,
		"subtitle_languages":["en","fr"],"bit_depth":10,"frame_rate":23.976,"bitrate":8000000,"facts_version":2,
		"inspection_size":2700000000,"inspection_modified":"1700000000000000000"}`
	files := `WITH RECURSIVE k(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM k WHERE i < ?)
		INSERT INTO files(created_at, created_by, updated_at, updated_by, version_id, relative_path, size, added_at, media_info, quality, origin, placed_by)
		SELECT v.created_at, v.created_by, v.updated_at, v.updated_by, v.id, 'f' || k.i, 1000, v.created_at,
		CASE WHEN ?2 = '{}' THEN '{}' ELSE json_set(?2, '$.inspection_size', v.id * 100 + k.i) END, ?3, 'imported', 'move'
		FROM versions v JOIN titles t ON t.id = v.title_id, k WHERE v.folder_name LIKE 'T%' AND t.kind = ?4`
	for _, step := range []struct {
		q    string
		args []any
	}{
		{`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 10000)
			INSERT INTO titles(created_at, created_by, updated_at, updated_by, kind, name, sort_name, metadata_source, why_added, state, status)
			SELECT created_at, created_by, updated_at, updated_by, CASE WHEN i <= 6000 THEN 'movie' WHEN i <= 9500 THEN 'show' ELSE 'artist' END,
			'T' || i, 't' || i, metadata_source, why_added, state, status
			FROM n, (SELECT * FROM titles LIMIT 1)`, nil},
		{`INSERT INTO versions(created_at, created_by, updated_at, updated_by, title_id, label, pick_rules_id, library_folder_id, folder_name, is_main)
			SELECT v.created_at, v.created_by, v.updated_at, v.updated_by, t.id, 'Main', v.pick_rules_id, v.library_folder_id, t.name, 1
			FROM titles t, (SELECT * FROM versions LIMIT 1) v WHERE t.name LIKE 'T%'`, nil},
		{files, []any{1, info, "{}", "movie"}},
		{files, []any{6, info, "{}", "show"}},
		{files, []any{6, "{}", `{"source":"flac"}`, "artist"}},
		// Every video file fills a Slot of its own, as an imported file does.
		{`INSERT INTO items(created_at, created_by, updated_at, updated_by, title_id, kind, name)
			SELECT f.created_at, f.created_by, f.updated_at, f.updated_by, v.title_id, 'episode', 'f' || f.id
			FROM files f JOIN versions v ON v.id = f.version_id JOIN titles t ON t.id = v.title_id WHERE t.kind != 'artist' AND v.folder_name LIKE 'T%'`, nil},
		{`INSERT INTO slots(created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id)
			SELECT f.created_at, f.created_by, f.updated_at, f.updated_by, i.id, f.version_id, 'in_library', f.id
			FROM files f JOIN items i ON i.name = 'f' || f.id`, nil},
	} {
		if err := s.Write(context.Background(), func(tx *sql.Tx) error {
			_, err := tx.Exec(step.q, step.args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	var st LibraryStats
	took := time.Duration(-1)
	for i := 0; i < 3 && (took < 0 || took > time.Second); i++ {
		start := time.Now()
		var err error
		if st, err = LibraryStatsOf(context.Background(), s, nil); err != nil {
			t.Fatal(err)
		}
		took = time.Since(start)
	}
	if took > time.Second {
		t.Fatalf("took %v", took)
	}
	if m := kindOf(t, st, "movies"); m.Titles != 6001 || m.Files != 6001 {
		t.Fatalf("movies %+v", m)
	}
	if sh := kindOf(t, st, "shows"); sh.Titles != 3500 || sh.Files != 21000 || bucket(t, sh, "video_codec", "hevc").Files != 21000 {
		t.Fatalf("shows %+v", sh)
	}
	if mu := kindOf(t, st, "music"); mu.Titles != 500 || mu.Files != 3000 || bucket(t, mu, "container", "flac").Titles != 500 {
		t.Fatalf("music %+v", mu)
	}
	// Worst case for a list: a bucket with no files reads every show file.
	for _, b := range []string{"hevc", "h264"} {
		start := time.Now()
		page, err := libraryStatFiles(context.Background(), s, "show", statFacts[slices.IndexFunc(statFacts, func(f statFact) bool { return f.key == "video_codec" })], b, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("list %s: %d files in %v", b, len(page.Files), time.Since(start))
		if took := time.Since(start); took > time.Second {
			t.Fatalf("list %s took %v", b, took)
		}
	}
}

func TestLibraryStatFilesMatchBuckets(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	ctx := context.Background()
	infos := make([]map[string]any, 54)
	for i := range infos[:51] {
		infos[i] = map[string]any{"inspection_status": "error"}
	}
	infos[51] = map[string]any{}
	infos[52] = map[string]any{"inspection_status": "unsupported"}
	infos[53] = map[string]any{"inspection_status": "complete", "container": "matroska"}
	statsFile(t, s, "movie", "Movie", Quality{}, infos...)
	statsFile(t, s, "artist", "Artist", Quality{Source: "flac"}, map[string]any{})

	st, err := LibraryStatsOf(ctx, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	fact := statFacts[3] // container
	first, err := libraryStatFiles(ctx, s, "movie", fact, "unknown", 0)
	if err != nil || len(first.Files) != 50 || first.Next == 0 {
		t.Fatalf("first page has %d files, next %d, error %v", len(first.Files), first.Next, err)
	}
	last, err := libraryStatFiles(ctx, s, "movie", fact, "unknown", first.Next)
	want := bucket(t, kindOf(t, st, "movies"), fact.key, "unknown").Files
	if err != nil || len(last.Files)+len(first.Files) != want || last.Next != 0 {
		t.Fatalf("last page has %d files, next %d, error %v", len(last.Files), last.Next, err)
	}
	if len(last.Files) != 1 || last.Files[0].ID <= first.Next {
		t.Fatalf("last page should contain only the remaining file: %+v", last)
	}
	unchecked, err := libraryStatFiles(ctx, s, "movie", fact, "unchecked", 0)
	if err != nil || len(unchecked.Files) != 1 || unchecked.Files[0].TitleID == 0 || filepath.Base(unchecked.Files[0].Path) != "Movie51" || !filepath.IsAbs(unchecked.Files[0].Path) {
		t.Fatalf("unchecked movie files: %+v, %v", unchecked, err)
	}
	music, err := libraryStatFiles(ctx, s, "artist", fact, "unchecked", 0)
	if err != nil || len(music.Files) != 0 {
		t.Fatalf("music with an extension-based container: %+v, %v", music, err)
	}
	// Every bucket lists as many files as it counts.
	for _, k := range statKinds {
		for _, f := range statFacts {
			for _, b := range kindOf(t, st, k.name).Facts[f.key] {
				n, after := 0, int64(0)
				for {
					page, err := libraryStatFiles(ctx, s, k.title, f, b.Value, after)
					if err != nil {
						t.Fatal(err)
					}
					n += len(page.Files)
					if after = page.Next; after == 0 {
						break
					}
				}
				if n != b.Files {
					t.Errorf("%s %s %s lists %d files, counts %d", k.name, f.key, b.Value, n, b.Files)
				}
			}
		}
	}
}

// A trailer is a main file no Slot holds. It is not one of the title's files.
func TestLibraryStatsLeavesOutTrailers(t *testing.T) {
	s, _ := openTest(t, database.Options{})
	id := statsFile(t, s, "movie", "Dune", Quality{}, map[string]any{})
	err := s.Write(context.Background(), func(tx *sql.Tx) error {
		var vid int64
		if err := tx.QueryRow("SELECT id FROM versions WHERE title_id = ?", id).Scan(&vid); err != nil {
			return err
		}
		f := File{VersionID: vid, SlotIDs: []int64{}, RelativePath: "Trailers/Dune-trailer.mkv", Size: 10, AddedAt: time.Now().UTC(),
			Languages: []string{}, MediaInfo: map[string]any{}, Origin: "found", PlacedBy: "move", Role: "main", State: "present"}
		_, err := database.Insert(tx, "files", &f, database.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := LibraryStatsOf(context.Background(), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := kindOf(t, st, "movies"); m.Files != 1 || m.Bytes != 100 {
		t.Fatalf("movies %+v", m)
	}
	n, err := TitleSize(context.Background(), s.Read(), id)
	if err != nil || n != 100 {
		t.Fatalf("size %d %v", n, err)
	}
	copies, err := TitleCopies(context.Background(), s.Read(), TitleSelection{})
	if err != nil || copies[id].FileID == 0 {
		t.Fatalf("copies %+v %v", copies, err)
	}
}
