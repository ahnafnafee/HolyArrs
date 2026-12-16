package sources

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func explainSourcesPlan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN failed for %q: %v", query, err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestSourcesBatchQueryPlans(t *testing.T) {
	s, _ := openStore(t)
	db := s.Read()

	cases := []struct {
		name      string
		query     string
		args      []any
		wantIndex string
		forbid    string
	}{
		{
			name:      "files_by_id",
			query:     "SELECT id FROM files WHERE " + filesByIDWhereSQL,
			args:      []any{`[1,2,3]`},
			wantIndex: "INTEGER PRIMARY KEY",
			forbid:    "SCAN files",
		},
		{
			name:      "releases_seen_batch",
			query:     releasesSeenBatchSQL,
			args:      []any{int64(1), `["a","b"]`},
			wantIndex: "releases_source_name",
			forbid:    "SCAN r",
		},
		{
			name:      "group_releases_noted_batch",
			query:     groupReleasesNotedBatchSQL,
			args:      []any{int64(1), `["a","b"]`},
			wantIndex: "sqlite_autoindex_group_releases_1",
			forbid:    "SCAN group_releases",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := explainSourcesPlan(t, db, tc.query, tc.args...)
			if !strings.Contains(plan, tc.wantIndex) {
				t.Fatalf("expected %q in plan, got:\n%s", tc.wantIndex, plan)
			}
			if strings.Contains(plan, tc.forbid) {
				t.Fatalf("unexpected %q in plan:\n%s", tc.forbid, plan)
			}
		})
	}
}

func TestReleasesSeenBatchParity(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	now := database.FormatTime(time.Now().UTC())

	srcID := addSource(t, s, "FeedSrc", "http://example.invalid", 1, "enabled")
	err := s.Write(ctx, func(tx *sql.Tx) error {
		ins := func(name, foundBy, state string) error {
			_, err := tx.Exec(`INSERT INTO releases(
				created_at, created_by, updated_at, updated_by,
				source_id, name, protocol, link_ref, found_by, state
			) VALUES (?, '{"kind":"system"}', ?, '{"kind":"system"}', ?, ?, 'torrent', 'magnet:?xt=urn:btih:0', ?, ?)`,
				now, now, srcID, name, foundBy, state)
			return err
		}
		for _, row := range [][3]string{
			{"refused-twice", "feed", "refused"},
			{"refused-twice", "feed", "refused"},
			{"feed-chosen", "feed", "chosen"},
			{"hand-judged", "hand_search", "judged"},
			{"hand-refused", "hand_search", "refused"},
			{"mixed-refused-and-judged", "feed", "refused"},
			{"mixed-refused-and-judged", "hand_search", "judged"},
		} {
			if err := ins(row[0], row[1], row[2]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	items := []Item{
		{Title: "unseen"},
		{Title: "refused-twice"},
		{Title: "refused-twice"},
		{Title: "feed-chosen"},
		{Title: "hand-judged"},
		{Title: "hand-refused"},
		{Title: "mixed-refused-and-judged"},
	}
	batch, err := releasesSeen(ctx, s.Read(), srcID, items)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		wantSeen, wantRefused, err := releaseSeen(ctx, s.Read(), srcID, it.Title)
		if err != nil {
			t.Fatal(err)
		}
		got := batch[it.Title]
		if got.seen != wantSeen || got.refused != wantRefused {
			t.Fatalf("item %q: batch=(%v, %d), want=(%v, %d)", it.Title, got.seen, got.refused, wantSeen, wantRefused)
		}
	}
}

func TestSlotCurrentBatchParity(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()

	rules, err := mediafiles.DefaultRules(ctx, s.Read(), "show")
	if err != nil {
		t.Fatal(err)
	}
	pr := mediafiles.PickRules{Body: rules}

	var ti mediafiles.Title
	var ver mediafiles.Version
	var items []mediafiles.Item
	var slots []mediafiles.Slot

	err = s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url, enabled)
			VALUES ('2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}', 'Plex', 'plex', 'http://plex', 1)`); err != nil {
			return err
		}
		if err := mediafiles.ReplaceServerCopies(tx, 1, []mediafiles.ServerCopyRow{
			{
				Kind: "show", Ref: "tmdb:77",
				Copy: mediafiles.ServerCopy{Season: 1, Episode: 2, Name: "Demo.S01E02.720p.WEB-DL", MediaInfo: map[string]any{"resolution": "720p"}},
			},
		}); err != nil {
			return err
		}
		lf := &mediafiles.LibraryFolder{Kind: "show", Path: "/tv", Health: "ok"}
		lfID, err := database.Insert(tx, "library_folders", lf, domain.System)
		if err != nil {
			return err
		}
		prRec := &mediafiles.PickRules{Name: "Show Rules", Body: rules}
		prID, err := database.Insert(tx, "pick_rules", prRec, domain.System)
		if err != nil {
			return err
		}
		ti = mediafiles.Title{
			Kind: "show", Name: "Demo", SortName: "demo", MetadataSource: "local",
			NewPartsPolicy: "all", ReleaseGate: "released", GateDriver: "none",
			WhyAdded: "by_hand", Status: "running", State: "active",
			SourceIDs: map[string]string{"tmdb": "77"}, Aliases: []string{}, MusicTypes: []string{}, Artwork: []string{},
		}
		ti.ID, err = database.Insert(tx, "titles", &ti, domain.System)
		if err != nil {
			return err
		}
		if err := mediafiles.SetUpgradeOverServer(tx, ti.ID); err != nil {
			return err
		}
		ver = mediafiles.Version{
			TitleID: ti.ID, Label: "Main", IsMain: true, LibraryFolderID: lfID,
			PickRulesID: prID, FolderName: "Demo", KeepUpToDate: true,
			AudioLanguages: []string{"eng"},
		}
		ver.ID, err = database.Insert(tx, "versions", &ver, domain.System)
		if err != nil {
			return err
		}
		relName := "Demo.S01E01.1080p.WEB-DL.x264-GRP"
		f := &mediafiles.File{
			VersionID: ver.ID, RelativePath: "Demo/Season 01/Demo.S01E01.1080p.WEB-DL.mkv",
			Role: "main", State: "present", Origin: "imported", PlacedBy: "hardlink",
			AddedAt: time.Now().UTC(), SlotIDs: []int64{}, Languages: []string{},
			Size: 2 << 30, ReleaseName: &relName,
			MediaInfo: map[string]any{"resolution": "1080p"},
		}
		fID, err := database.Insert(tx, "files", f, domain.System)
		if err != nil {
			return err
		}
		for ep := 1; ep <= 3; ep++ {
			s1, e := 1, ep
			epName := fmt.Sprintf("Ep %d", ep)
			it := mediafiles.Item{
				TitleID: ti.ID, Kind: "episode", Name: &epName,
				Numbers:      mediafiles.Numbers{Season: &s1, Episode: &e},
				KeepUpToDate: true,
			}
			it.ID, err = database.Insert(tx, "items", &it, domain.System)
			if err != nil {
				return err
			}
			sl := mediafiles.Slot{ItemID: it.ID, VersionID: ver.ID, State: "wanted"}
			if ep == 1 {
				sl.FileID = &fID
				sl.State = "in_library"
			}
			sl.ID, err = database.Insert(tx, "slots", &sl, domain.System)
			if err != nil {
				return err
			}
			items = append(items, it)
			slots = append(slots, sl)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	batch := newSlotCurrentBatch(ctx, s.Read(), ti, ver, slots, pr)
	for i := range slots {
		wantCur, wantHas := currentOfFile(ctx, s.Read(), ti, slots[i], pr)
		gotCur, gotHas := batch.of(ctx, s.Read(), items[i], slots[i])
		if gotHas != wantHas || !reflect.DeepEqual(gotCur, wantCur) {
			t.Fatalf("ep %d: batch=(%+v, %v), want=(%+v, %v)", i+1, gotCur, gotHas, wantCur, wantHas)
		}
	}
}

func TestPickWinnerLinearParity(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	cases := []struct {
		name string
		vs   []mediafiles.Verdict
	}{
		{
			name: "contiguous_with_gives_way",
			vs: []mediafiles.Verdict{
				{Passed: true, Rank: 2},
				{Passed: true, Rank: 1, HoldUntil: &future, Reasons: []mediafiles.Reason{{Rule: "stalled"}}},
				{Passed: false, Rank: 0},
				{Passed: true, Rank: 3},
			},
		},
		{
			name: "duplicate_rank_and_gap",
			vs: []mediafiles.Verdict{
				{Passed: true, Rank: 1},
				{Passed: true, Rank: 1},
				{Passed: true, Rank: 3}, // gap at rank 2
			},
		},
		{
			name: "none_passed",
			vs: []mediafiles.Verdict{
				{Passed: false, Rank: 1},
			},
		},
	}

	oldOrder := func(vs []mediafiles.Verdict) []int {
		order := make([]int, 0, len(vs))
		for r := 1; ; r++ {
			i := -1
			for k := range vs {
				if vs[k].Passed && vs[k].Rank == r {
					i = k
				}
			}
			if i < 0 {
				break
			}
			order = append(order, i)
		}
		return order
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantOrder := oldOrder(tc.vs)
			byRank := make([]int, len(tc.vs)+1)
			for r := range byRank {
				byRank[r] = -1
			}
			for k := range tc.vs {
				if r := tc.vs[k].Rank; tc.vs[k].Passed && r >= 1 && r <= len(tc.vs) {
					byRank[r] = k
				}
			}
			gotOrder := make([]int, 0, len(tc.vs))
			for r := 1; r <= len(tc.vs) && byRank[r] >= 0; r++ {
				gotOrder = append(gotOrder, byRank[r])
			}
			if !slices.Equal(gotOrder, wantOrder) {
				t.Fatalf("order=%v, want=%v", gotOrder, wantOrder)
			}
		})
	}
}

func BenchmarkPickWinner(b *testing.B) {
	store, err := database.Open(b.TempDir(), database.Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	const n = 500
	baseAll := make([]found, n)
	baseVs := make([]mediafiles.Verdict, n)
	for i := 0; i < n; i++ {
		baseAll[i] = found{item: Item{Protocol: "torrent"}}
		baseVs[i] = mediafiles.Verdict{Passed: true, Rank: n - i}
	}
	s := &Searcher{Store: store, HasDownloader: func(context.Context, string) bool { return true }}
	ctx := context.Background()
	now := time.Now().UTC()
	vs := make([]mediafiles.Verdict, n)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(vs, baseVs)
		if got := s.pickWinner(ctx, baseAll, vs, now); got != n-1 {
			b.Fatalf("winner=%d, want %d", got, n-1)
		}
	}
}
