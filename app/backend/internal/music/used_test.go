package music

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// quietRig is an install with no music folder, its real background work
// ready to start, and a count of everything that work asks or stores.
type quietRig struct {
	*askRig
	calls    atomic.Int32 // questions to the metadata server
	covers   atomic.Int32 // covers of the pages stored ahead
	packages atomic.Int32 // pictures of the artist packages stored
}

func newQuietRig(t *testing.T, check time.Duration) *quietRig {
	t.Helper()
	q := &quietRig{askRig: tplRig(t)}
	on, gap := musicPreloadOn, musicPreloadGap
	musicPreloadOn, musicPreloadGap = true, 0
	q.api.visited.check = check
	noMusicFolder(t, q.st)
	d := q.api.Deps
	pools, shelves, charts := d.MusicPools, d.MusicShelves, d.MusicCharts
	d.MusicPools = func(ctx context.Context, etag string) ([]byte, string, error) {
		q.calls.Add(1)
		return pools(ctx, etag)
	}
	d.MusicShelves = func(ctx context.Context, region string) (metadata.MusicShelves, error) {
		q.calls.Add(1)
		return shelves(ctx, region)
	}
	d.MusicCharts = func(ctx context.Context, region, kind, genre string) (metadata.MusicChart, error) {
		q.calls.Add(1)
		return charts(ctx, region, kind, genre)
	}
	q.api.musicPre.warm = func(context.Context, preloadKey) bool { q.covers.Add(1); return true }
	q.api.Packages = &PackageSync{Store: q.st, Source: &countedPackages{calls: &q.calls},
		Pictures: func(context.Context, string, string, string, string) bool { q.packages.Add(1); return true }}
	ctx, cancel := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	t.Cleanup(func() {
		cancel()
		loops.Wait()
		quitMusic(t, q.api)
		musicPreloadOn, musicPreloadGap = on, gap
	})
	q.api.Start(ctx)
	for _, l := range q.api.MusicLoops() {
		loops.Add(1)
		go func() { defer loops.Done(); _ = l.Run(ctx) }()
	}
	return q
}

type countedPackages struct {
	onePackage
	calls *atomic.Int32
}

func (c *countedPackages) MusicPackages(ctx context.Context, since int64, limit int) (metadata.PackagePage, error) {
	c.calls.Add(1)
	return c.onePackage.MusicPackages(ctx, since, limit)
}

// quiet fails when the background work asked or stored anything.
func (q *quietRig) quiet(t *testing.T, when string) {
	t.Helper()
	time.Sleep(musicPlanWarmDelay + 1500*time.Millisecond)
	if c, p, k := q.calls.Load(), q.covers.Load(), q.packages.Load(); c+p+k != 0 {
		t.Fatalf("%s: %d questions to the server, %d page covers, %d package pictures", when, c, p, k)
	}
}

// busy waits until the page covers and the package pictures arrive.
func (q *quietRig) busy(t *testing.T, when string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if q.covers.Load() > 0 && q.packages.Load() > 0 {
			return
		}
	}
	t.Fatalf("%s: %d page covers, %d package pictures", when, q.covers.Load(), q.packages.Load())
}

// quitMusic waits until no background work of music runs any more.
func quitMusic(t *testing.T, a *API) {
	t.Helper()
	buf := make([]byte, 1<<22)
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		all := string(buf[:runtime.Stack(buf, true)])
		if !strings.Contains(all, ").runPreload(") && !strings.Contains(all, ").preloadWarm") && !strings.Contains(all, "(*PackageSync).Run(") && !strings.Contains(all, "music.(*Handlers).Start.func") {
			// The work's last step holds this lock: after it, its reads are over.
			a.musicPre.mu.Lock()
			defer a.musicPre.mu.Unlock()
			return
		}
	}
	t.Fatal("music's background work did not end")
}

func noMusicFolder(t *testing.T, s *database.Store) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM library_folders WHERE kind = 'music'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func addFolder(t *testing.T, s *database.Store, kind string) {
	t.Helper()
	if err := s.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := database.Insert(tx, "library_folders", &mediafiles.LibraryFolder{Path: filepath.Join(t.TempDir(), kind), Kind: kind, Label: kind, Health: "ok", SameDiskAs: []int64{}}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// Movies and shows only: nothing of music is asked or stored. The first
// music folder starts all of it, without a restart.
func TestMusicWorkWaitsForAMusicFolder(t *testing.T) {
	q := newQuietRig(t, 50*time.Millisecond)
	addFolder(t, q.st, "movie")
	addFolder(t, q.st, "show")
	q.quiet(t, "no music folder")
	addFolder(t, q.st, "music")
	q.busy(t, "after the first music folder")
}

// Every page the covers are stored for starts the work at once, long before
// the next look for a folder.
func TestMusicWorkStartsWithAVisit(t *testing.T) {
	for _, path := range []string{
		"/api/v1/explore/music?region=US", "/api/v1/explore/new/music?region=US", "/api/v1/music/genre/rock?region=US",
		"/api/v1/music/browse/mood/chill?region=US", "/api/v1/music/browse-tiles?region=US",
		"/api/v1/explore/music/rising", "/api/v1/music-trending?kind=album",
	} {
		t.Run(strings.SplitN(path, "?", 2)[0], func(t *testing.T) {
			q := newQuietRig(t, time.Hour)
			q.owner.get(path)
			q.busy(t, "after opening "+path)
		})
	}
}

// The web app fetches an artist or album page ahead when its link is on
// screen, so those are no visit; nor is a picture.
func TestMusicLinksAreNoVisit(t *testing.T) {
	q := newQuietRig(t, 50*time.Millisecond)
	for _, path := range []string{"/api/v1/music/artists/" + syncArtist, "/api/v1/music/albums/" + syncAlbum, "/api/v1/music-trending/art/album/" + syncAlbum} {
		q.owner.get(path)
	}
	q.quiet(t, "music links only")
}

// New & Popular's movie and show pages start the Music tab's lists, and with
// them the lists' covers, only once music is used.
func TestMoviePagesStartNoMusicUnused(t *testing.T) {
	for _, folder := range []bool{false, true} {
		_, s := discoverRig(t, newDiscoverTMDB(t).provider())
		noMusicFolder(t, s)
		if folder {
			addFolder(t, s, "music")
		}
		var asked atomic.Int32
		pics := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			asked.Add(1)
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("\xff\xd8\xff synthetic"))
		}))
		art := &library.ArtworkCache{Dir: filepath.Join(t.TempDir(), "art"), Allowed: []string{pics.URL + "/"}, HTTP: pics.Client()}
		var lists atomic.Int32
		a := New(Server{Store: s, Metadata: newDiscoverTMDB(t).provider(), Library: &library.Service{Store: s, Artwork: art}, ImageBase: pics.URL + "/metadata/v1/img", Version: "test",
			Deps: Deps{MusicTrending: func(_ context.Context, kind, region string) (metadata.MusicTrend, error) {
				lists.Add(1)
				return metadata.MusicTrend{Kind: kind, Region: region, Items: []metadata.MusicTrendItem{{Rank: 1, MBID: trendGroup, Title: "ARIRANG", Artist: "BTS"}}}, nil
			}}})
		musicNew = musicNewStore{}
		t.Cleanup(func() { musicNew = musicNewStore{} })
		a.WarmNew()
		for end := time.Now().Add(5 * time.Second); folder && asked.Load() == 0 && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		if !folder {
			time.Sleep(time.Second)
		}
		for building := true; building; time.Sleep(10 * time.Millisecond) {
			musicNew.mu.Lock()
			building = musicNew.building
			musicNew.mu.Unlock()
		}
		a.music.prefetching.Wait()
		pics.Close()
		if gotLists, gotCovers := lists.Load() > 0, asked.Load() > 0; gotLists != folder || gotCovers != folder {
			t.Fatalf("music folder %v: lists asked %v, covers asked %v", folder, gotLists, gotCovers)
		}
	}
}

// Music is used from the first music folder or the first visit on; a Kid, who
// gets no music, is no visit.
func TestMusicUsed(t *testing.T) {
	ctx := context.Background()
	k := newKidRig(t)
	noMusicFolder(t, k.st)
	addFolder(t, k.st, "movie")
	k.kai.get("/api/v1/explore/music")
	if k.api.musicUsed(ctx) {
		t.Fatal("used with a movie folder and a Kid's visit")
	}
	k.owner.get("/api/v1/explore/music")
	if !k.api.musicUsed(ctx) {
		t.Fatal("not used after the owner's visit")
	}
	r := newAskRig(t)
	noMusicFolder(t, r.st)
	if r.api.musicUsed(ctx) {
		t.Fatal("used with no music folder and no visit")
	}
	if _, err := mediafiles.StandInFolder(ctx, r.st, "music", domain.System); err != nil {
		t.Fatal(err)
	}
	if !r.api.musicUsed(ctx) {
		t.Fatal("not used with music kept without a folder")
	}
}

// A stop ends the wait.
func TestWaitMusicUsedStops(t *testing.T) {
	r := newAskRig(t)
	noMusicFolder(t, r.st)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if r.api.waitMusicUsed(ctx) {
		t.Fatal("music used without a folder or a visit")
	}
}

// An older copy of the artist packages is not refreshed while music is
// unused, so nothing is answered from it: pages ask the server instead.
func TestOldPackagesAnswerNothingWhileWaiting(t *testing.T) {
	s := openStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := (&PackageSync{Store: s, Source: &onePackage{}}).SyncOnce(ctx); err != nil {
		t.Fatal(err)
	}
	waiting, wanted := make(chan struct{}), make(chan struct{})
	p := &PackageSync{Store: s, Source: &onePackage{}, Wait: func(context.Context) bool { close(waiting); <-wanted; return true }}
	go p.Run(ctx)
	<-waiting
	if _, ok := p.LocalArtist(ctx, syncArtist); ok {
		t.Fatal("the artist came from the old copy")
	}
	if _, ok := p.LocalAlbumArtist(ctx, syncAlbum); ok || p.HasAlbum(syncAlbum) {
		t.Fatal("the album came from the old copy")
	}
	close(wanted)
	for end := time.Now().Add(5 * time.Second); !p.HasAlbum(syncAlbum); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the copy does not answer once music is used")
		}
	}
	if _, ok := p.LocalArtist(ctx, syncArtist); !ok {
		t.Fatal("the artist does not come from the copy once music is used")
	}
}

// The first visit starts the first pass over the covers. While it runs, pages
// keep all their rows instead of only those with enough covers stored so far.
func TestFirstVisitorsGetWholePages(t *testing.T) {
	r := tplRig(t)
	on, gap := musicPreloadOn, musicPreloadGap
	musicPreloadOn, musicPreloadGap = true, 0
	stored, release := make(chan struct{}, 1), make(chan struct{})
	var n atomic.Int32
	r.api.musicPre.warm = func(context.Context, preloadKey) bool {
		if n.Add(1) > 30 {
			select {
			case stored <- struct{}{}:
			default:
			}
			<-release
		}
		return true
	}
	var free sync.Once
	t.Cleanup(func() {
		free.Do(func() { close(release) })
		quitMusic(t, r.api)
		musicPreloadOn, musicPreloadGap = on, gap
	})
	rows := func() int {
		var a tplAnswer
		if err := json.Unmarshal(r.owner.call("GET", "/api/v1/music/genre/rock?region=US", "", 200), &a); err != nil {
			t.Fatal(err)
		}
		return len(a.Rows)
	}
	first := rows()
	<-stored
	if during := rows(); during != first {
		t.Fatalf("%d rows on the first visit, %d while the covers are being stored", first, during)
	}
	free.Do(func() { close(release) })
	waitPreload(t, r.api)
	if after := rows(); after != first {
		t.Fatalf("%d rows on the first visit, %d with every cover stored", first, after)
	}
}

// After a restart the covers are on disk already, so rows are checked against
// them during the pass too; a new install's are not.
func TestMostlyStored(t *testing.T) {
	_, s := discoverRig(t, newDiscoverTMDB(t).provider())
	art := &library.ArtworkCache{Dir: t.TempDir()}
	a := New(Server{Store: s, Library: &library.Service{Store: s, Artwork: art}, ImageBase: "https://pictures.test/metadata/v1/img", Version: "test"})
	keys := []preloadKey{{"album", syncAlbum}, {"artist", syncArtist}, {"album", syncOther}}
	for n, want := range []bool{false, false, true, true} {
		if got := a.mostlyStored(keys); got != want {
			t.Fatalf("%d of %d stored: %v", n, len(keys), got)
		}
		if n < len(keys) {
			name := library.ArtworkName(a.musicArtSrc(keys[n].kind, keys[n].mbid, "500", ""))
			if err := os.WriteFile(filepath.Join(art.Dir, name), []byte("\xff\xd8\xff synthetic"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if a.mostlyStored(nil) {
		t.Fatal("nothing asked counts as stored")
	}
}

// coverRig is a new install whose covers are kept in a folder, and the covers
// its first pass stores, in order.
func coverRig(t *testing.T) (*askRig, *library.ArtworkCache, []preloadKey) {
	t.Helper()
	r := tplRig(t)
	art := &library.ArtworkCache{Dir: t.TempDir()}
	r.api.s.Library.Artwork, r.api.s.ImageBase = art, "https://pictures.test/metadata/v1/img"
	now := time.Now().UTC()
	seen := map[preloadKey]bool{}
	var keys []preloadKey
	for _, k := range r.api.preloadItems(r.api.musicBundle(context.Background(), now), "us", now) {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return r, art, keys
}

// After a restart most covers are on disk, so rows are checked against them
// while the pass runs. With only the first ones there they are not yet.
func TestRowsAreCheckedDuringThePassAfterARestart(t *testing.T) {
	for _, all := range []bool{true, false} {
		r, art, keys := coverRig(t)
		if !all {
			keys = keys[:150]
		}
		for _, k := range keys {
			if err := os.WriteFile(filepath.Join(art.Dir, library.ArtworkName(r.api.musicArtSrc(k.kind, k.mbid, "500", ""))), []byte("\xff\xd8\xff synthetic"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		on, gap := musicPreloadOn, musicPreloadGap
		musicPreloadOn, musicPreloadGap = true, 0
		begun, release := make(chan struct{}, 1), make(chan struct{})
		var n atomic.Int32
		r.api.musicPre.warm = func(context.Context, preloadKey) bool {
			if n.Add(1) > 5 {
				select {
				case begun <- struct{}{}:
				default:
				}
				<-release
			}
			return true
		}
		r.api.tplPreload(r.api.musicBundle(context.Background(), time.Now().UTC()), "us")
		<-begun
		got := r.api.artReady()
		close(release)
		waitPreload(t, r.api)
		quitMusic(t, r.api)
		musicPreloadOn, musicPreloadGap = on, gap
		if got != all {
			t.Fatalf("every cover on disk %v: rows checked during the pass %v", all, got)
		}
	}
}

// Switching Music on while the app runs starts the package copy, and switching
// it off stops it, both without a restart.
func TestMusicSwitchStartsAndStopsThePackages(t *testing.T) {
	s := openStore(t)
	addFolder(t, s, "music")
	pc := musicOffControl(t, s)
	var calls, pictures atomic.Int32
	a := newTestAPI(Server{Store: s, Parts: pc, Version: "test", Packages: &PackageSync{Store: s, Every: 20 * time.Millisecond, Source: &countedPackages{calls: &calls},
		Pictures: func(context.Context, string, string, string, string) bool { pictures.Add(1); return true }}})
	a.visited.check = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); quitMusic(t, a) })
	a.Start(ctx)
	time.Sleep(300 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatal("the packages were asked for with Music off")
	}
	if err := pc.Set(ctx, parts.Music, true, domain.System); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); pictures.Load() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the packages did not start once Music was on")
		}
	}
	if err := pc.Set(ctx, parts.Music, false, domain.System); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // a copy under way may end
	n := calls.Load()
	time.Sleep(500 * time.Millisecond)
	if more := calls.Load() - n; more != 0 {
		t.Fatalf("the packages were asked for %d more times with Music off", more)
	}
}

// A visit before Music was switched off does not keep the waiting work busy.
func TestWaitMusicUsedRestsWhileMusicIsOff(t *testing.T) {
	s := openStore(t)
	var asked atomic.Int32
	a := newTestAPI(Server{Store: s, Parts: musicOffControl(t, s), Version: "test"})
	on := a.PartIsOn
	a.PartIsOn = func(p parts.Part) bool { asked.Add(1); return on(p) }
	a.visited.check = 50 * time.Millisecond
	close(a.visited.opened())
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if a.waitMusicUsed(ctx) {
		t.Fatal("music used with Music off")
	}
	if n := asked.Load(); n > 20 {
		t.Fatalf("looked %d times in 300 ms", n)
	}
}
