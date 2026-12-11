package library

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const gib = int64(1) << 30

// fakeDisk is what the disk checks see for one folder path.
type fakeDisk struct {
	free, size int64
	disk       string
	state      string
}

// fakeDisks swaps the disk checks for the table disks (by folder path) and
// the running downloads for running (download id: folder ids, and what
// each brings), until the test ends.
func fakeDisks(t *testing.T, disks map[string]*fakeDisk, folders map[int64][]int64, running map[int64]PendingDownload) {
	t.Helper()
	check, size, id, active := placeCheck, placeDiskSize, placeDiskID, activeDownloadFolders
	t.Cleanup(func() {
		placeCheck, placeDiskSize, placeDiskID, activeDownloadFolders = check, size, id, active
		SetPendingDownloads(nil)
	})
	placeCheck = func(lf mediafiles.LibraryFolder, _ []string) Health {
		d, ok := disks[lf.Path]
		if !ok {
			return Health{State: "missing", Reason: "not there", FreeSpace: -1}
		}
		st := d.state
		if st == "" {
			st = "ok"
		}
		return Health{State: st, FreeSpace: d.free}
	}
	placeDiskSize = func(p string) int64 {
		if d, ok := disks[p]; ok {
			return d.size
		}
		return -1
	}
	placeDiskID = func(p string) string {
		if d, ok := disks[p]; ok {
			return d.disk
		}
		return ""
	}
	activeDownloadFolders = func(context.Context, database.Lister) (map[int64][]int64, error) { return folders, nil }
	SetPendingDownloads(func(_ context.Context, ids []int64) map[int64]PendingDownload {
		out := map[int64]PendingDownload{}
		for _, id := range ids {
			if p, ok := running[id]; ok {
				out[id] = p
			}
		}
		return out
	})
}

// group adds a storage group and turns storage groups on.
func group(t *testing.T, s *database.Store, name string, prio int, strategy string, minFree int64, ids ...int64) StorageGroup {
	t.Helper()
	switchGroups(t, s, true)
	g, err := AddStorageGroup(context.Background(), s, StorageGroupInput{Name: &name, Priority: &prio, Strategy: &strategy, MinFreeSpace: &minFree, FolderIDs: &ids}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func switchGroups(t *testing.T, s *database.Store, on bool) {
	t.Helper()
	if err := ChangeStorageGroups(context.Background(), s, StorageGroupsChange{On: &on}, domain.System); err != nil {
		t.Fatal(err)
	}
}

// place picks the folder for a new title and keeps the round robin turn, as
// a successful add does.
func place(t *testing.T, s *database.Store, kind string) (mediafiles.LibraryFolder, error) {
	t.Helper()
	lf, _, turn, err := TitleFolder(context.Background(), s, 0, kind, 0, nil, false, domain.System)
	KeepTurn(context.Background(), s, turn)
	return lf, err
}

func TestNoStorageGroupKeepsTheFirstFolder(t *testing.T) {
	s := open(t)
	a, b := addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{a.Path: {free: gib, size: 10 * gib, disk: "a"}, b.Path: {free: 9 * gib, size: 10 * gib, disk: "b"}}, nil, nil)
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != a.ID {
		t.Fatalf("got %d err %v, want the first folder %d", lf.ID, err, a.ID)
	}
	// A group of shows only leaves movies as they were.
	sh := addShowFolder(t, s)
	group(t, s, "Shows", 1, StrategyMostFree, 0, sh.ID)
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != a.ID {
		t.Fatalf("with a show group: got %d err %v", lf.ID, err)
	}
	// A turned-off group counts as none.
	g := group(t, s, "Main", 2, StrategyMostFree, 0, b.ID)
	off := false
	if _, err := EditStorageGroup(context.Background(), s, g.ID, StorageGroupInput{Enabled: &off}, domain.System); err != nil {
		t.Fatal(err)
	}
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != a.ID {
		t.Fatalf("turned off: got %d err %v", lf.ID, err)
	}
}

func TestMostFreeThenFallBackToManual(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	h, i, k, e := addFolder(t, s), addFolder(t, s), addFolder(t, s), addFolder(t, s)
	disks := map[string]*fakeDisk{
		h.Path: {free: 50 * gib, size: 100 * gib, disk: "h"},
		i.Path: {free: 80 * gib, size: 400 * gib, disk: "i"},
		k.Path: {free: 500 * gib, size: 1000 * gib, disk: "k"},
		e.Path: {free: 300 * gib, size: 1000 * gib, disk: "e"},
	}
	fakeDisks(t, disks, nil, nil)
	group(t, s, "Secondary", 2, StrategyManual, 0, k.ID, e.ID)
	group(t, s, "Main", 1, StrategyMostFree, 20*gib, h.ID, i.ID)

	if lf, err := place(t, s, "movie"); err != nil || lf.ID != i.ID {
		t.Fatalf("most free: got %d err %v, want %d", lf.ID, err, i.ID)
	}
	// I fills up below what Main keeps free: H is next.
	disks[i.Path].free = 10 * gib
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != h.ID {
		t.Fatalf("after I filled: got %d err %v, want %d", lf.ID, err, h.ID)
	}
	// Both full: Secondary leaves the pick to the person.
	disks[h.Path].free = 5 * gib
	_, err := place(t, s, "movie")
	var choose *ChooseFolderError
	if !errors.As(err, &choose) || choose.Group != "Secondary" || len(choose.Choices) != 2 || choose.Choices[0].ID != k.ID || choose.Choices[1].ID != e.ID {
		t.Fatalf("manual: %v", err)
	}
	// A pick by hand always wins, even a folder of a full group.
	if lf, _, _, err := TitleFolder(ctx, s, h.ID, "movie", 0, nil, false, domain.System); err != nil || lf.ID != h.ID {
		t.Fatalf("by hand: got %d err %v", lf.ID, err)
	}
	// Adding a movie with no folder says what to do.
	if _, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System); !errors.As(err, &choose) {
		t.Fatalf("add: %v", err)
	}
	// Every folder full: a clear refusal naming each.
	disks[k.Path].free, disks[e.Path].free = 1<<20, 1<<20
	_, err = place(t, s, "movie")
	var none *NoStorageError
	if !errors.As(err, &none) || len(none.Reasons) != 4 || !strings.Contains(err.Error(), "must stay free") {
		t.Fatalf("none: %v", err)
	}
}

func TestMostFreePercentAndUnusableFolders(t *testing.T) {
	s := open(t)
	a, b, c := addFolder(t, s), addFolder(t, s), addFolder(t, s)
	disks := map[string]*fakeDisk{
		a.Path: {free: 400 * gib, size: 4000 * gib, disk: "a"}, // 10%
		b.Path: {free: 100 * gib, size: 200 * gib, disk: "b"},  // 50%
		c.Path: {free: 900 * gib, size: 1000 * gib, disk: "c", state: "read_only"},
	}
	fakeDisks(t, disks, nil, nil)
	group(t, s, "Pool", 1, StrategyMostFreePercent, 0, a.ID, b.ID, c.ID)
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != b.ID {
		t.Fatalf("got %d err %v, want %d", lf.ID, err, b.ID)
	}
	p, err := PlaceNewTitle(context.Background(), s, PlaceRequest{Kind: "movie"}, true)
	if err != nil || len(p.Passed) != 1 || !strings.Contains(p.Passed[0], "read_only") {
		t.Fatalf("passed %v err %v", p.Passed, err)
	}
}

func TestRoundRobinTakesTurnsAndSkipsFullFolders(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b, c := addFolder(t, s), addFolder(t, s), addFolder(t, s)
	disks := map[string]*fakeDisk{
		a.Path: {free: 10 * gib, size: 100 * gib, disk: "a"},
		b.Path: {free: 10 * gib, size: 100 * gib, disk: "b"},
		c.Path: {free: 10 * gib, size: 100 * gib, disk: "c"},
	}
	fakeDisks(t, disks, nil, nil)
	// The group's own order (c, a, b) sets the turns, not the folder ids.
	g := group(t, s, "Spread", 1, StrategyRoundRobin, 0, c.ID, a.ID, b.ID)
	var got []int64
	for range 4 {
		lf, err := place(t, s, "movie")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, lf.ID)
	}
	if want := []int64{c.ID, a.ID, b.ID, c.ID}; !equalIDs(got, want) {
		t.Fatalf("turns %v, want %v", got, want)
	}
	// A look does not take a turn.
	if p, err := PlaceNewTitle(ctx, s, PlaceRequest{Kind: "movie"}, true); err != nil || p.Folder.ID != a.ID {
		t.Fatalf("dry: %+v %v", p, err)
	}
	if lf, _ := place(t, s, "movie"); lf.ID != a.ID {
		t.Fatalf("after dry: %d", lf.ID)
	}
	// b is full: its turn passes to c.
	disks[b.Path].free = 1 << 20
	if lf, _ := place(t, s, "movie"); lf.ID != c.ID {
		t.Fatalf("skip full: %d", lf.ID)
	}
	// The turn is kept per kind and survives an edit of the group.
	name := "Spread out"
	if _, err := EditStorageGroup(ctx, s, g.ID, StorageGroupInput{Name: &name}, domain.System); err != nil {
		t.Fatal(err)
	}
	var back StorageGroup
	if err := getStorageGroup(ctx, s.Read(), g.ID, &back); err != nil || back.LastPicked["movie"] != c.ID {
		t.Fatalf("kept turn %+v err %v", back.LastPicked, err)
	}
}

func TestRunningDownloadsCountOncePerDisk(t *testing.T) {
	s := open(t)
	a, a2, b := addFolder(t, s), addFolder(t, s), addFolder(t, s)
	disks := map[string]*fakeDisk{
		a.Path:  {free: 100 * gib, size: 1000 * gib, disk: "one"},
		a2.Path: {free: 100 * gib, size: 1000 * gib, disk: "one"},
		b.Path:  {free: 70 * gib, size: 1000 * gib, disk: "two"},
		"/dl":   {disk: "two"},
	}
	// Download 1 goes to a and a2, both on disk one: 40 GB counted once.
	// Download 2 is saved on disk two and goes to b there: it is hardlinked,
	// so only the 5 GB it still has to fetch counts.
	fakeDisks(t, disks, map[int64][]int64{1: {a.ID, a2.ID}, 2: {b.ID}},
		map[int64]PendingDownload{1: {Size: 40 * gib, Left: 10 * gib, SavePath: "/elsewhere"}, 2: {Size: 50 * gib, Left: 5 * gib, SavePath: "/dl"}})
	group(t, s, "Main", 1, StrategyMostFree, 0, a.ID, a2.ID, b.ID)
	// a and a2: 100 - 40 = 60 GB; b: 70 - 5 = 65 GB.
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != b.ID {
		t.Fatalf("got %d err %v, want %d", lf.ID, err, b.ID)
	}
	got := pendingByDisk(context.Background(), s.Read(), map[int64]mediafiles.LibraryFolder{a.ID: a, a2.ID: a2, b.ID: b})
	if got["disk:one"] != 40*gib || got["disk:two"] != 5*gib {
		t.Fatalf("pending %v", got)
	}
}

func TestFolderPickRulesMustFit(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b := addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{a.Path: {free: 900 * gib, size: 1000 * gib, disk: "a"}, b.Path: {free: 100 * gib, size: 1000 * gib, disk: "b"}}, nil, nil)
	ids := twoPickRules(t, s)
	setFolderRules(t, s, a.ID, ids[0])
	group(t, s, "Main", 1, StrategyMostFree, 0, a.ID, b.ID)
	if lf, _, _, err := TitleFolder(ctx, s, 0, "movie", ids[1], nil, false, domain.System); err != nil || lf.ID != b.ID {
		t.Fatalf("other rules: got %d err %v, want %d", lf.ID, err, b.ID)
	}
	if lf, _, _, err := TitleFolder(ctx, s, 0, "movie", ids[0], nil, false, domain.System); err != nil || lf.ID != a.ID {
		t.Fatalf("its rules: got %d err %v, want %d", lf.ID, err, a.ID)
	}
}

func TestStorageGroupRefusals(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b := addFolder(t, s), addFolder(t, s)
	group(t, s, "Main", 1, StrategyMostFree, 0, a.ID)
	str := func(v string) *string { return &v }
	num := func(v int) *int { return &v }
	ids := func(v ...int64) *[]int64 { return &v }
	cases := []struct {
		in   StorageGroupInput
		want error
	}{
		{StorageGroupInput{Name: str("  ")}, ErrGroupName},
		{StorageGroupInput{Name: str("main")}, ErrGroupNameTaken},
		{StorageGroupInput{Name: str("X"), Priority: num(0)}, ErrGroupPriority},
		{StorageGroupInput{Name: str("X"), Priority: num(1)}, ErrPriorityTaken},
		{StorageGroupInput{Name: str("X"), Strategy: str("fastest")}, ErrGroupStrategy},
		{StorageGroupInput{Name: str("X"), FolderIDs: ids(9999)}, ErrGroupFolder},
	}
	for _, c := range cases {
		if _, err := AddStorageGroup(ctx, s, c.in, domain.System); !errors.Is(err, c.want) {
			t.Errorf("%+v: got %v, want %v", c.in, err, c.want)
		}
	}
	var in *FolderInGroupError
	if _, err := AddStorageGroup(ctx, s, StorageGroupInput{Name: str("Other"), FolderIDs: ids(b.ID, a.ID)}, domain.System); !errors.As(err, &in) || in.Group != "Main" {
		t.Fatalf("folder in two groups: %v", err)
	}
	// A removed folder drops out of the group's list.
	g := group(t, s, "Other", 2, StrategyRoundRobin, 0, b.ID)
	if err := DeleteFolder(ctx, s, b.ID); err != nil {
		t.Fatal(err)
	}
	gs, err := ListStorageGroups(ctx, s.Read())
	if err != nil || len(gs) != 2 || gs[1].ID != g.ID || len(gs[1].FolderIDs) != 0 {
		t.Fatalf("groups %+v err %v", gs, err)
	}
	if err := DeleteStorageGroup(ctx, s, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := DeleteStorageGroup(ctx, s, g.ID); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The running downloads are found through the Slots waiting on them, in the
// folder of each Slot's Version; a Slot no longer waiting does not count.
func TestActiveDownloadFoldersReadsWaitingSlots(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	id, err := AddMovie(ctx, s, dune, AddOptions{}, nil, now, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	sl := slotsOf(t, s, id)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO downloaders (created_at, created_by, updated_at, updated_by, name, adapter, protocol, url)
			VALUES ('2026-01-01', '{}', '2026-01-01', '{}', 'q', 'qbittorrent', 'torrent', 'http://q')`)
		if err != nil {
			return err
		}
		dlr, _ := res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO downloads (created_at, created_by, updated_at, updated_by, downloader_id, external_id, started_by)
			VALUES ('2026-01-01', '{}', '2026-01-01', '{}', ?, 'x', '{}')`, dlr)
		if err != nil {
			return err
		}
		dl, _ := res.LastInsertId()
		_, err = tx.Exec("UPDATE slots SET active_download_id = ?, state = 'downloading' WHERE id = ?", dl, sl[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got, err := mediafiles.ActiveDownloadFolders(ctx, s.Read())
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v err %v", got, err)
	}
	for _, fs := range got {
		if len(fs) != 1 || fs[0] != lf.ID {
			t.Fatalf("folders %v", fs)
		}
	}
	// Done downloading but not imported yet still counts.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'importing' WHERE id = ?", sl[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := mediafiles.ActiveDownloadFolders(ctx, s.Read()); err != nil || len(got) != 1 {
		t.Fatalf("importing: %v err %v", got, err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE slots SET state = 'in_library' WHERE id = ?", sl[0].ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := mediafiles.ActiveDownloadFolders(ctx, s.Read()); err != nil || len(got) != 0 {
		t.Fatalf("after import: %v err %v", got, err)
	}
}

// Adds at the same time each take their own round robin turn.
func TestRoundRobinTurnsHoldUnderConcurrentAdds(t *testing.T) {
	s := open(t)
	disks := map[string]*fakeDisk{}
	var ids []int64
	for i := range 4 {
		lf := addFolder(t, s)
		disks[lf.Path] = &fakeDisk{free: 10 * gib, size: 100 * gib, disk: string(rune('a' + i))}
		ids = append(ids, lf.ID)
	}
	fakeDisks(t, disks, nil, nil)
	group(t, s, "Spread", 1, StrategyRoundRobin, 0, ids...)
	const adds = 8
	got := make(chan int64, adds)
	var wg sync.WaitGroup
	for range adds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lf, err := place(t, s, "movie")
			if err != nil {
				t.Error(err)
			}
			got <- lf.ID
		}()
	}
	wg.Wait()
	close(got)
	count := map[int64]int{}
	for id := range got {
		count[id]++
	}
	for _, id := range ids {
		if count[id] != adds/len(ids) {
			t.Fatalf("turns per folder %v, want %d each", count, adds/len(ids))
		}
	}
}

func TestStorageGroupsOffLeaveTheFirstFolder(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b := addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{a.Path: {free: gib, size: 10 * gib, disk: "a"}, b.Path: {free: 9 * gib, size: 10 * gib, disk: "b"}}, nil, nil)
	if StorageGroupsOn(ctx, s.Read()) {
		t.Fatal("storage groups start on")
	}
	group(t, s, "Main", 1, StrategyMostFree, 0, b.ID)
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != b.ID {
		t.Fatalf("on: got %d err %v, want %d", lf.ID, err, b.ID)
	}
	// Off: the group stays saved, and new titles go where they went before.
	switchGroups(t, s, false)
	if lf, err := place(t, s, "movie"); err != nil || lf.ID != a.ID {
		t.Fatalf("off: got %d err %v, want the first folder %d", lf.ID, err, a.ID)
	}
	if gs, err := ListStorageGroups(ctx, s.Read()); err != nil || len(gs) != 1 {
		t.Fatalf("off kept %d groups, err %v", len(gs), err)
	}
}

func TestStorageGroupOrder(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	name := func(v string) StorageGroupInput { return StorageGroupInput{Name: &v} }
	var ids []int64
	for _, n := range []string{"A", "B", "C"} {
		g, err := AddStorageGroup(ctx, s, name(n), domain.System)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, g.ID)
	}
	prios := func() []int64 {
		gs, err := ListStorageGroups(ctx, s.Read())
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, g := range gs {
			out = append(out, g.ID, int64(g.Priority))
		}
		return out
	}
	// A group added without a priority is tried after the others.
	if got := prios(); !equalIDs(got, []int64{ids[0], 1, ids[1], 2, ids[2], 3}) {
		t.Fatalf("new groups: %v", got)
	}
	order := []int64{ids[2], ids[0], ids[1]}
	if err := ChangeStorageGroups(ctx, s, StorageGroupsChange{Order: &order}, domain.System); err != nil {
		t.Fatal(err)
	}
	if got := prios(); !equalIDs(got, []int64{ids[2], 1, ids[0], 2, ids[1], 3}) {
		t.Fatalf("reordered: %v", got)
	}
	for _, bad := range [][]int64{{ids[0], ids[1]}, {ids[0], ids[0], ids[1]}, {ids[0], ids[1], 9999}} {
		if err := ChangeStorageGroups(ctx, s, StorageGroupsChange{Order: &bad}, domain.System); !errors.Is(err, ErrGroupOrder) {
			t.Errorf("order %v: got %v", bad, err)
		}
	}
	// Moving a group onto another's priority is refused.
	two := 2
	if _, err := EditStorageGroup(ctx, s, ids[2], StorageGroupInput{Priority: &two}, domain.System); !errors.Is(err, ErrPriorityTaken) {
		t.Fatalf("taken priority: %v", err)
	}
}

func TestRoundRobinTurnMovesOnlyWhenTheTitleIsMade(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a, b, c := addFolder(t, s), addFolder(t, s), addFolder(t, s)
	fakeDisks(t, map[string]*fakeDisk{
		a.Path: {free: 10 * gib, size: 100 * gib, disk: "a"},
		b.Path: {free: 10 * gib, size: 100 * gib, disk: "b"},
		c.Path: {free: 10 * gib, size: 100 * gib, disk: "c"},
	}, nil, nil)
	group(t, s, "Spread", 1, StrategyRoundRobin, 0, a.ID, b.ID, c.ID)
	pick := func() (mediafiles.LibraryFolder, *Turn) {
		t.Helper()
		lf, _, turn, err := TitleFolder(ctx, s, 0, "movie", 0, nil, false, domain.System)
		if err != nil {
			t.Fatal(err)
		}
		return lf, turn
	}
	// The first add is made: a. The second fails (a duplicate, say): its
	// turn is dropped, so the next add that is made gets b, not c.
	first, turn := pick()
	KeepTurn(ctx, s, turn)
	failed, turn := pick()
	DropTurn(turn)
	next, turn := pick()
	KeepTurn(ctx, s, turn)
	if first.ID != a.ID || failed.ID != b.ID || next.ID != b.ID {
		t.Fatalf("made %d, failed %d, next %d; want a, b, b", first.ID, failed.ID, next.ID)
	}
	// Two adds at once take different turns; the later stays held when the
	// earlier fails, and the one after goes on from it.
	x, tx := pick()
	y, ty := pick()
	DropTurn(tx)
	KeepTurn(ctx, s, ty)
	z, tz := pick()
	KeepTurn(ctx, s, tz)
	if x.ID != c.ID || y.ID != a.ID || z.ID != b.ID {
		t.Fatalf("at once: %d %d then %d; want c, a then b", x.ID, y.ID, z.ID)
	}
	// Keeping or dropping twice does nothing more.
	KeepTurn(ctx, s, tz)
	DropTurn(tz)
	DropTurn(nil)
	KeepTurn(ctx, s, nil)
}

// twoPickRules reads the ids of two Pick rules; the test is skipped without.
func twoPickRules(t *testing.T, s *database.Store) []int64 {
	t.Helper()
	var ids []int64
	rows, err := s.Read().QueryContext(context.Background(), "SELECT id FROM pick_rules ORDER BY id LIMIT 2")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) < 2 {
		t.Skip("needs two Pick rules")
	}
	return ids
}

// setFolderRules gives a Library folder Pick rules of its own.
func setFolderRules(t *testing.T, s *database.Store, folderID, rulesID int64) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE library_folders SET default_pick_rules_id = ? WHERE id = ?", rulesID, folderID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
