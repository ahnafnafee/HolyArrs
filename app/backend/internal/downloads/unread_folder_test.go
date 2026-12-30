package downloads

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
)

func writeJobFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Outside the save folder and every path pair a folder lists nothing, whatever
// its name looks like; a plain file is still listed, and a path that is not
// here keeps the name the client gave. A link is listed as before.
func TestFinishedOutsideTheRootsListsNoFolder(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "downloads")
	done := filepath.Join(base, "downloads2") // the root's name is its prefix
	writeJobFile(t, filepath.Join(root, "in", "a.mkv"))
	writeJobFile(t, filepath.Join(done, "Artist-Album.FLAC", "01.flac"))
	writeJobFile(t, filepath.Join(done, "Plain", "a.mkv"))
	writeJobFile(t, filepath.Join(done, "Loose.mkv"))
	elsewhere := []domain.PathMap{{Theirs: "/elsewhere", Ours: filepath.Join(base, "pair") + string(filepath.Separator)}}
	for content, want := range map[string]string{
		filepath.Join(done, "Artist-Album.FLAC"): "",
		filepath.Join(done, "Plain"):             "",
		filepath.Join(done, "Loose.mkv"):         "Loose.mkv",
		filepath.Join(done, "Gone.mkv"):          "Gone.mkv",
	} {
		save, files := readFinished(Job{ContentPath: content, SavePath: content, Size: 2048}, elsewhere, root)
		got := ""
		if len(files) == 1 {
			got = files[0].Name
		}
		wantSave := done
		if want == "" {
			wantSave = content // the job's own folder
		}
		if len(files) > 1 || got != want || save != wantSave {
			t.Errorf("%s: save %q files %+v", content, save, files)
		}
	}
	// A path pair with a trailing slash reads the folder.
	pair := []domain.PathMap{{Theirs: done + "/", Ours: done + "/"}}
	save, files := readFinished(Job{ContentPath: filepath.Join(done, "Artist-Album.FLAC")}, pair, root)
	if len(files) != 1 || files[0].Name != "Artist-Album.FLAC/01.flac" || save != done {
		t.Errorf("with a pair: save %q files %+v", save, files)
	}
	// An empty folder that is itself the only root was read: it is kept as the
	// folder, not its parent.
	empty := filepath.Join(done, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if save, files := readFinished(Job{ContentPath: empty}, nil, empty); len(files) != 0 || save != empty {
		t.Errorf("empty root: save %q files %+v", save, files)
	}
}

// Decypharr and zurg keep a one-file job in a folder named like the file. That
// one file is listed without a save folder or a path pair, as before; a folder
// that only looks like a file, or holds other files, still lists nothing.
func TestFinishedOutsideTheRootsFindsASameNamedFile(t *testing.T) {
	done := t.TempDir()
	writeJobFile(t, filepath.Join(done, "Movie.2019.mkv", "Movie.2019.mkv"))
	writeJobFile(t, filepath.Join(done, "Other.2019.mkv", "else.mkv"))
	if err := os.MkdirAll(filepath.Join(done, "Deep.mkv", "Deep.mkv"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"Movie.2019.mkv": 1, "Other.2019.mkv": 0, "Deep.mkv": 0} {
		content := filepath.ToSlash(filepath.Join(done, name))
		save, files := readFinished(Job{ContentPath: content, Size: 2048}, nil, "")
		if len(files) != want || want == 1 && (files[0].Name != name || save != filepath.ToSlash(done)) || want == 0 && save != content {
			t.Errorf("%s: save %q files %+v", name, save, files)
		}
	}
}

// A link outside the roots keeps the name and size the client gave, whether it
// leads to a file, a folder or nothing, and whether links are followed.
func TestFinishedOutsideTheRootsKeepsALink(t *testing.T) {
	was := importer.FollowLinks
	t.Cleanup(func() { importer.FollowLinks = was })
	base := t.TempDir()
	root, done, mount := filepath.Join(base, "downloads"), filepath.Join(base, "done"), filepath.Join(base, "mount")
	writeJobFile(t, filepath.Join(mount, "a.mkv"))
	if err := os.MkdirAll(done, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"file.mkv": filepath.Join(mount, "a.mkv"), "folder.mkv": mount, "dead.mkv": filepath.Join(mount, "gone.mkv")} {
		if err := os.Symlink(target, filepath.Join(done, name)); err != nil {
			t.Skipf("no symlinks here: %v", err)
		}
		for _, follow := range []bool{false, true} {
			importer.FollowLinks = follow
			save, files := readFinished(Job{ContentPath: filepath.Join(done, name), Size: 7}, nil, root)
			if save != done || len(files) != 1 || files[0].Name != name || files[0].Size != 7 {
				t.Errorf("%s, followed %v: save %q files %+v", name, follow, save, files)
			}
		}
	}
}

// A one-file job that is a link on a same-path mount is placed when links are
// followed, and one that leads nowhere says to check the mount and can be
// imported again.
func TestSingleLinkJobOutsideTheRoots(t *testing.T) {
	was := importer.FollowLinks
	t.Cleanup(func() { importer.FollowLinks = was })
	importer.FollowLinks = true
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			done, mount := completed(t), t.TempDir()
			target, link := filepath.Join(mount, k.file), filepath.Join(done, k.folder+".1", k.file)
			writeJobFile(t, target)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
			u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(link, k.folder))
			if sl := u.w.slot(t); sl.State != mediafiles.SlotInLibrary {
				t.Fatalf("slot %s reason %v", sl.State, sl.LastReason)
			}
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			dead := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(link, k.folder))
			if got := dead.reason(t); !strings.Contains(got, "link to a file that is not there") || !importer.CanImportAgain(got) {
				t.Fatalf("dead link: %q", got)
			}
		})
	}
}

type unreadKind struct {
	name, folder, file string
	make               func(t *testing.T, w *world)
}

// unreadKinds turns the movie world into a show's episode or an artist's track.
var unreadKinds = []unreadKind{
	{"movie", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS", "Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS.mkv", func(*testing.T, *world) {}},
	{"show", "Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS", "Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS.mkv", func(t *testing.T, w *world) {
		w.exec(t, "UPDATE titles SET kind = 'show', name = 'Copper Valley', sort_name = 'copper valley', year = 2025, episode_order = 'aired'")
		w.exec(t, "UPDATE library_folders SET kind = 'show'")
		w.exec(t, `UPDATE items SET kind = 'episode', numbers = '{"season":1,"episode":1}', name = 'The Mill'`)
		w.exec(t, "UPDATE releases SET name = 'Copper.Valley.S01E01.1080p.WEB.H264-HOLYARRS'")
	}},
	{"music", "Lab.Band-First.Light.2020.FLAC", "01 - Dawn.flac", func(t *testing.T, w *world) {
		w.exec(t, "UPDATE titles SET kind = 'artist', name = 'Lab Band', sort_name = 'lab band', year = NULL")
		w.exec(t, "UPDATE library_folders SET kind = 'music'")
		w.exec(t, "UPDATE versions SET pick_rules_id = (SELECT id FROM pick_rules WHERE name = 'Lossless first')")
		w.exec(t, "UPDATE releases SET name = 'Lab Band - First Light (2020) [FLAC]'")
		if err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
			var title int64
			if err := tx.QueryRow("SELECT id FROM titles").Scan(&title); err != nil {
				return err
			}
			p := &mediafiles.Part{TitleID: title, Kind: "album", Name: "First Light", SourceIDs: map[string]string{},
				Pressings: []mediafiles.Pressing{}, SecondaryTypes: []string{}, Included: true}
			if _, err := database.Insert(tx, "parts", p, domain.System); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE items SET kind = 'track', part_id = ?, numbers = '{"disc":1,"track":1}', name = 'Dawn'`, p.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}},
}

// nzbgetDone and sabDone are finished jobs as the two clients report them.
func nzbgetDone(dir, name string) Job {
	j := nzbgetRow{NZBName: name, DestDir: dir, Status: "SUCCESS/ALL", FileSizeLo: 2048}.job(true)
	j.ID = hash
	return j
}

func sabDone(storage, name string) Job {
	j := sabHistorySlot{Name: name, Status: "Completed", Storage: storage, Bytes: 2048}.job()
	j.ID = hash
	return j
}

type unreadWorld struct {
	w       *world
	m       *Manager
	id      int64
	library string
}

// unreadJob is a finished Usenet job of kind k, read as the poll reads it and
// imported for real, with the save folder at root.
func unreadJob(t *testing.T, k unreadKind, root, adapter string, j Job) unreadWorld {
	t.Helper()
	w, m := setup(t)
	id := grabbed(t, w, m)
	k.make(t, w)
	library := t.TempDir()
	w.exec(t, "UPDATE library_folders SET path = ?", library)
	w.exec(t, "UPDATE downloaders SET protocol = 'usenet', adapter = ?", adapter)
	w.exec(t, `INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('what_to_pick', 'import_size_floors', 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')
		ON CONFLICT (grp, key) DO UPDATE SET value = excluded.value`)
	useEngine(m, &jobEngine{job: j})
	m.SavePath = root
	save, files := readFinished(j, nil, root)
	seen := []domain.SeenFile{}
	for _, f := range files {
		seen = append(seen, domain.SeenFile{Name: f.Name, Size: f.Size, Progress: 1})
	}
	list, err := json.Marshal(seen)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET files_seen = ?, state = 'finished', progress = 1, save_path = ?, finished_at = '2026-01-01T00:00:00Z' WHERE id = ?", string(list), save, id)
	w.exec(t, "UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", id, w.slotID)
	im := &importer.Importer{Store: w.s, SavePath: root}
	m.OnFinished = func(ctx context.Context, id int64) {
		if _, err := im.Import(ctx, id, false, domain.System); err != nil {
			t.Errorf("import: %v", err)
		}
	}
	m.OnFinished(context.Background(), id)
	return unreadWorld{w, m, id, library}
}

func (u unreadWorld) reason(t *testing.T) string {
	t.Helper()
	sl := u.w.slot(t)
	if sl.State != mediafiles.SlotNeedsADecision || sl.LastReason == nil {
		t.Fatalf("slot %s reason %v", sl.State, sl.LastReason)
	}
	return *sl.LastReason
}

func (u unreadWorld) wantReason(t *testing.T, want string) {
	t.Helper()
	if got := u.reason(t); got != want {
		t.Fatalf("reason %q, want %q", got, want)
	}
}

func (u unreadWorld) importAgain(t *testing.T) {
	t.Helper()
	if err := u.m.ImportAgain(context.Background(), u.id, luis); err != nil {
		t.Fatal(err)
	}
}

// wantImported checks the Slot is in the Library, hardlinked from src.
func (u unreadWorld) wantImported(t *testing.T, src string) {
	t.Helper()
	if sl := u.w.slot(t); sl.State != mediafiles.SlotInLibrary {
		t.Fatalf("slot %s reason %v", sl.State, sl.LastReason)
	}
	from, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	linked := false
	_ = filepath.WalkDir(u.library, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			fi, err := os.Stat(p)
			linked = linked || err == nil && os.SameFile(from, fi)
		}
		return nil
	})
	if !linked {
		t.Fatalf("%s is not hardlinked into the Library", src)
	}
}

func (u unreadWorld) addPair(t *testing.T, dir string) {
	t.Helper()
	list, err := json.Marshal([]domain.PathMap{{Theirs: dir, Ours: dir}})
	if err != nil {
		t.Fatal(err)
	}
	u.w.exec(t, "UPDATE downloaders SET path_map = ?", string(list))
}

func unreadLine(dir string) string {
	return "HolyArrs doesn't read the folder this download is saved in: " + dir +
		"; add a path pair for it or for a folder above it in Settings › Downloaders, or press Test there, then import again"
}

// completed is a category's folder of finished jobs, outside the save folder.
func completed(t *testing.T) string {
	return filepath.Join(t.TempDir(), "completed")
}

// A job that is one file keeps importing from a mount at the same path, as
// SABnzbd reports it (in a folder of its own), with no pair and no save folder
// over it.
func TestSingleFileJobOutsideTheRootsImports(t *testing.T) {
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			file := filepath.Join(completed(t), k.folder+".1", k.file)
			writeJobFile(t, file)
			u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(file, k.folder))
			u.wantImported(t, file)
		})
	}
}

// A job's folder in a readable place HolyArrs does not read: the card names
// the folder the jobs share, and after the path pair Import again imports.
func TestImportOfAFolderNotRead(t *testing.T) {
	for _, k := range unreadKinds {
		for adapter, job := range map[string]func(string, string) Job{"nzbget": nzbgetDone, "sabnzbd": sabDone} {
			t.Run(k.name+"/"+adapter, func(t *testing.T) {
				done := completed(t)
				dir := filepath.Join(done, k.folder)
				writeJobFile(t, filepath.Join(dir, k.file))
				u := unreadJob(t, k, t.TempDir(), adapter, job(dir, k.folder))
				u.wantReason(t, unreadLine(done))
				if !importer.CanImportAgain(u.reason(t)) {
					t.Fatal("Import again is not offered")
				}
				u.importAgain(t)
				u.wantReason(t, unreadLine(done))
				u.addPair(t, done)
				u.importAgain(t)
				u.wantImported(t, filepath.Join(dir, k.file))
				if d := u.w.download(t, u.id); d.SavePath != done || u.w.countDownloads(t) != 1 {
					t.Fatalf("saved in %q", d.SavePath)
				}
			})
		}
	}
}

type goneEngine struct{ Engine }

func (goneEngine) Get(context.Context, string) (Job, error) { return Job{}, ErrNotFound }

// A row stored before: NZBGet's job folder as the save path and no files. The
// line still names the folder the jobs share, also when the client no longer
// has the job.
func TestImportAgainOfAnOldRowNamesTheSharedFolder(t *testing.T) {
	for _, k := range unreadKinds {
		for _, kept := range []bool{true, false} {
			t.Run(k.name+map[bool]string{true: "/in history", false: "/gone"}[kept], func(t *testing.T) {
				done := completed(t)
				dir := filepath.Join(done, k.folder)
				writeJobFile(t, filepath.Join(dir, k.file))
				u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
				u.w.exec(t, "UPDATE downloads SET save_path = ?", dir)
				u.w.exec(t, "UPDATE slots SET last_reason = 'no file in the download matched this movie; match the files by hand'")
				if !kept {
					useEngine(u.m, goneEngine{})
				}
				u.importAgain(t)
				u.wantReason(t, unreadLine(done))
				if d := u.w.download(t, u.id); d.SavePath != dir {
					t.Fatalf("saved in %q, want %q", d.SavePath, dir)
				}
				u.addPair(t, done)
				useEngine(u.m, &jobEngine{job: nzbgetDone(dir, k.folder)})
				u.importAgain(t)
				u.wantImported(t, filepath.Join(dir, k.file))
			})
		}
	}
}

// A row stored before with its folder as one file: the import of the old list
// writes what the old version wrote, and Import again reads the folder anew.
func TestImportAgainDropsAFolderListedAsAFile(t *testing.T) {
	const notPlain = "the file could not be placed: the source is not a plain file (a symlink or something else)"
	for _, c := range []struct {
		name   string
		kind   unreadKind
		folder string
		old    string // "" when the name matches nothing, and another line says so
	}{
		{"movie", unreadKinds[0], unreadKinds[0].folder + ".REPACK.mkv", notPlain},
		{"show", unreadKinds[1], unreadKinds[1].folder + ".REPACK.mkv", notPlain},
		{"music", unreadKinds[2], "01. Dawn.flac", notPlain},
		{"album", unreadKinds[2], unreadKinds[2].folder, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			done := completed(t)
			dir := filepath.Join(done, c.folder)
			writeJobFile(t, filepath.Join(dir, c.kind.file))
			u := unreadJob(t, c.kind, t.TempDir(), "sabnzbd", sabDone(dir, c.folder))
			old := func() {
				u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", `[{"name":"`+c.folder+`","size":2048,"progress":1}]`, done)
				u.w.exec(t, "UPDATE slots SET state = 'downloading', last_reason = NULL")
				u.m.OnFinished(context.Background(), u.id)
				got := u.reason(t)
				t.Logf("old row: %s", got)
				if c.old != "" && got != c.old || !importer.CanImportAgain(got) {
					t.Fatalf("old row: %q", got)
				}
			}
			old()
			u.importAgain(t)
			if got := u.reason(t); !strings.HasPrefix(got, "HolyArrs doesn't read the folder") || !strings.Contains(got, done) {
				t.Fatalf("reason %q", got)
			}
			if d := u.w.download(t, u.id); !slices.Equal(d.FilesSeen, []domain.SeenFile{}) {
				t.Fatalf("files %v", d.FilesSeen)
			}
			old()
			u.addPair(t, done)
			u.importAgain(t)
			u.wantImported(t, filepath.Join(dir, c.kind.file))
		})
	}
}

// An old folder-as-file row whose job left the client is read from where the
// row says it is.
func TestImportAgainOfAFolderListedAsAFileWithTheJobGone(t *testing.T) {
	k := unreadKinds[0]
	done := completed(t)
	folder := k.folder + ".REPACK.mkv"
	writeJobFile(t, filepath.Join(done, folder, k.file))
	u := unreadJob(t, k, t.TempDir(), "sabnzbd", sabDone(filepath.Join(done, folder), folder))
	u.w.exec(t, "UPDATE downloads SET files_seen = ?, save_path = ?", `[{"name":"`+folder+`","size":2048,"progress":1}]`, done)
	useEngine(u.m, goneEngine{})
	u.addPair(t, done)
	u.importAgain(t)
	u.wantImported(t, filepath.Join(done, folder, k.file))
}

// The owner's Test in Settings > Downloaders keeps the folder as a path pair,
// and Import again then imports the same download.
func TestImportOfAFolderNotReadAfterTest(t *testing.T) {
	k := unreadKinds[0]
	done := completed(t)
	dir := filepath.Join(done, k.folder)
	writeJobFile(t, filepath.Join(dir, k.file))
	u := unreadJob(t, k, t.TempDir(), "nzbget", nzbgetDone(dir, k.folder))
	u.wantReason(t, unreadLine(done))

	v, err := secrets.Open(context.Background(), u.w.s, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	u.m.FromVault = v.Get
	user, category, allow := "u", "movies", true
	d, err := Add(context.Background(), u.w.s, v, Input{Name: "Tested", Adapter: "nzbget", URL: saveRootRig{}.nzbget(t, done),
		Username: &user, Secret: "p", Category: &category, AllowLocal: &allow}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	u.w.exec(t, "UPDATE downloads SET downloader_id = ?", d.ID)
	u.w.exec(t, "UPDATE releases SET name = ?", k.folder)
	u.m.Engine = nil
	u.m.mu.Lock()
	u.m.engines = nil
	u.m.mu.Unlock()
	srv := webRig(t, &Web{Store: u.w.s, Metadata: metadata.Lab(), Secrets: v, Downloads: u.m})
	do(t, "POST", srv.URL+"/api/v1/downloaders/"+itoa(d.ID)+"/test", "", 200)
	var tested domain.Downloader
	if err := database.Get(context.Background(), u.w.s.Read(), "downloaders", d.ID, &tested); err != nil {
		t.Fatal(err)
	}
	if want := []domain.PathMap{{Theirs: done, Ours: done}}; !slices.Equal(tested.PathMap, want) {
		t.Fatalf("path pairs %+v, want %+v", tested.PathMap, want)
	}
	// Nobody presses Import again: Test asked for the waiting import itself.
	u.waitImported(t, filepath.Join(dir, k.file))
}

// A folder inside the save folder that was read and holds no matching file
// still says that no file matched.
func TestImportOfAReadFolderKeepsNoMatch(t *testing.T) {
	for _, k := range unreadKinds {
		t.Run(k.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, k.folder)
			writeJobFile(t, filepath.Join(dir, "notes.txt"))
			u := unreadJob(t, k, root, "sabnzbd", sabDone(dir, k.folder))
			if got := u.reason(t); !strings.HasPrefix(got, "no file in the download matched") {
				t.Fatalf("reason %q", got)
			}
		})
	}
}
