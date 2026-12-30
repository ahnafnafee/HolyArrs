package arrapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// fileRig is the hook rig's Library with real files on disk and a Library
// service, so file deletes run end to end. on is the "Let these apps
// delete files" switch.
type fileRig struct {
	*hookRig
	lib      sendLib
	on       bool
	son, rad http.Handler
}

func newFileRig(t *testing.T) *fileRig {
	r := &fileRig{hookRig: newHookRig(t)}
	r.lib = r.library()
	d := Deps{Store: r.st, Library: &library.Service{Store: r.st}, Now: func() time.Time { return pinClock },
		DeleteFiles: func(context.Context) bool { return r.on }}
	r.son, r.rad = Sonarr(d), Radarr(d)
	return r
}

func (r *fileRig) call(side, method, path string) (int, string) {
	r.t.Helper()
	srv := r.son
	if side == "radarr" {
		srv = r.rad
	}
	req := httptest.NewRequest(method, "/"+side+"/api/v3/"+path, nil)
	req = req.WithContext(webserver.ContextWith(req.Context(), r.caller))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// root is the Library folder of a Version.
func (r *fileRig) root(version int64) string {
	r.t.Helper()
	var p string
	if err := r.st.Read().QueryRow("SELECT lf.path FROM library_folders lf JOIN versions v ON v.library_folder_id = lf.id WHERE v.id = ?", version).Scan(&p); err != nil {
		r.t.Fatal(err)
	}
	return p
}

// file writes rel under the Version's folder and records it as an
// imported main file on the Slots.
func (r *fileRig) file(version int64, rel string, slots ...int64) int64 {
	r.t.Helper()
	full := filepath.Join(r.root(version), rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("video"), 0o644); err != nil {
		r.t.Fatal(err)
	}
	f := &mediafiles.File{SlotIDs: slots, VersionID: version, RelativePath: rel, Size: 5, AddedAt: pinClock,
		Quality: mediafiles.Quality{Resolution: 1080, Source: "web_dl"}, Languages: []string{}, MediaInfo: map[string]any{}, Origin: "imported",
		PlacedBy: "move", Role: "main", State: "present"}
	var id int64
	if err := r.st.Write(context.Background(), func(tx *sql.Tx) error {
		var err error
		if id, err = database.Insert(tx, "files", f, domain.System); err != nil {
			return err
		}
		for _, s := range slots {
			if _, err := tx.Exec("UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", id, s); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		r.t.Fatal(err)
	}
	return id
}

func (r *fileRig) onDisk(version int64, rel string) bool {
	_, err := os.Stat(filepath.Join(r.root(version), rel))
	return err == nil
}

func (r *fileRig) slotFile(slot int64) (state string, file sql.NullInt64) {
	r.t.Helper()
	if err := r.st.Read().QueryRow("SELECT state, file_id FROM slots WHERE id = ?", slot).Scan(&state, &file); err != nil {
		r.t.Fatal(err)
	}
	return state, file
}

// DELETE /episodefile/{id} takes one episode file (here one holding two
// episodes) to the holding folder only while the switch is on, and GET
// /episodefile/{id} answers it as the list does.
func TestDeleteEpisodeFile(t *testing.T) {
	r := newFileRig(t)
	one := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv", r.lib.slots["e1"])
	two := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E02-E03.mkv", r.lib.slots["e2"], r.lib.slots["e3"])
	wide := r.file(r.lib.wideVer, "Lab Show 4K/Season 1/Lab Show - S01E01 2160p.mkv", r.lib.slots["4k1"])

	st, b := r.call("sonarr", "GET", "episodefile/"+itoa(two))
	var f struct {
		ID, SeriesID int64
		SeasonNumber int
		RelativePath string
	}
	if st != 200 || json.Unmarshal([]byte(b), &f) != nil || f.ID != two || f.SeriesID != r.lib.show || f.SeasonNumber != 1 || !strings.HasSuffix(f.RelativePath, "S01E02-E03.mkv") {
		t.Fatalf("one episode file: %d %s", st, b)
	}
	// Unknown, another Version's file and a movie's file are not episode files.
	for _, id := range []int64{999999, wide} {
		if st, _ := r.call("sonarr", "GET", "episodefile/"+itoa(id)); st != 404 {
			t.Fatalf("GET episodefile/%d: %d", id, st)
		}
		if st, _ := r.call("sonarr", "DELETE", "episodefile/"+itoa(id)); st != 404 {
			t.Fatalf("DELETE episodefile/%d: %d", id, st)
		}
	}

	// Switch off: refused, nothing changes.
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(two)); st != 409 || !strings.Contains(b, "Let these apps delete files") {
		t.Fatalf("switch off: %d %s", st, b)
	}
	if !r.onDisk(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E02-E03.mkv") {
		t.Fatal("the file went with the switch off")
	}
	if s, _ := r.slotFile(r.lib.slots["e2"]); s != "in_library" {
		t.Fatalf("slot changed with the switch off: %s", s)
	}

	r.on = true
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(two)); st != 200 || strings.TrimSpace(b) != "{}" {
		t.Fatalf("delete: %d %s", st, b)
	}
	if r.onDisk(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E02-E03.mkv") {
		t.Fatal("the file is still in place")
	}
	held, _ := filepath.Glob(filepath.Join(r.root(r.lib.mainVer), importer.HoldingDir, "*", "Lab Show", "Season 1", "Lab Show - S01E02-E03.mkv"))
	if len(held) != 1 {
		t.Fatal("the file is not in the holding folder")
	}
	for _, s := range []string{"e2", "e3"} {
		if state, file := r.slotFile(r.lib.slots[s]); state != "wanted" || file.Valid {
			t.Fatalf("%s: %s %v", s, state, file)
		}
	}
	// The other files, the show and the first episode stay.
	if !r.onDisk(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv") || !r.onDisk(r.lib.wideVer, "Lab Show 4K/Season 1/Lab Show - S01E01 2160p.mkv") {
		t.Fatal("another file was touched")
	}
	if st, _ := r.call("sonarr", "GET", "series/"+itoa(r.lib.show)); st != 200 {
		t.Fatalf("the show went: %d", st)
	}
	st, b = r.call("sonarr", "GET", "episode?seriesId="+itoa(r.lib.show))
	var eps []struct {
		EpisodeNumber int
		HasFile       bool
		Monitored     bool
	}
	if st != 200 || json.Unmarshal([]byte(b), &eps) != nil || len(eps) != 3 {
		t.Fatalf("episodes: %d %s", st, b)
	}
	// As in Sonarr, the episodes stay kept up to date while the owner's
	// "deleted files" switch is off (its default).
	for _, e := range eps {
		if e.HasFile != (e.EpisodeNumber == 1) || !e.Monitored {
			t.Fatalf("episode %d after the delete: %+v", e.EpisodeNumber, e)
		}
	}
	st, b = r.call("sonarr", "GET", "episodefile?seriesId="+itoa(r.lib.show))
	if st != 200 || !strings.Contains(b, `"id":`+itoa(one)) || strings.Contains(b, `"id":`+itoa(two)+",") {
		t.Fatalf("files after the delete: %d %s", st, b)
	}
	var kind string
	_ = r.st.ReadEvents().QueryRow("SELECT kind FROM events WHERE kind = ? AND title_id = ?", domain.EventEpisodesRemoved, r.lib.show).Scan(&kind)
	if kind != domain.EventEpisodesRemoved {
		t.Fatal("no episodes-removed event, so hooks and media servers are not told")
	}
	// Gone now.
	if st, _ := r.call("sonarr", "DELETE", "episodefile/"+itoa(two)); st != 404 {
		t.Fatalf("again: %d", st)
	}
}

// A file in a look-only Library folder is kept and the reason answered;
// the episode keeps its file and stays kept up to date.
func TestDeleteEpisodeFileLookOnly(t *testing.T) {
	r := newFileRig(t)
	r.on = true
	one := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv", r.lib.slots["e1"])
	r.exec("UPDATE library_folders SET look_only = 1")
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(one)); st != 409 || !strings.Contains(b, "look-only") {
		t.Fatalf("look-only: %d %s", st, b)
	}
	if !r.onDisk(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv") {
		t.Fatal("the file went")
	}
	var keep int
	_ = r.st.Read().QueryRow("SELECT keep_up_to_date FROM items WHERE id = (SELECT item_id FROM slots WHERE id = ?)", r.lib.slots["e1"]).Scan(&keep)
	if s, _ := r.slotFile(r.lib.slots["e1"]); s != "in_library" || keep != 1 {
		t.Fatalf("changed: %s keep %d", s, keep)
	}
}

// Deleting one episode file leaves the other copies of that episode, and a
// protected other copy does not hold it back.
func TestDeleteEpisodeFileKeepsOtherCopies(t *testing.T) {
	r := newFileRig(t)
	r.on = true
	one := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv", r.lib.slots["e1"])
	wide := r.file(r.lib.wideVer, "Lab Show 4K/Season 1/Lab Show - S01E01 2160p.mkv", r.lib.slots["4k1"])
	r.exec("UPDATE files SET protected = 1 WHERE id = " + itoa(wide))
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(one)); st != 200 {
		t.Fatalf("delete: %d %s", st, b)
	}
	if !r.onDisk(r.lib.wideVer, "Lab Show 4K/Season 1/Lab Show - S01E01 2160p.mkv") {
		t.Fatal("the 4K copy went too")
	}
	if s, f := r.slotFile(r.lib.slots["4k1"]); s != "in_library" || f.Int64 != wide {
		t.Fatalf("4K slot: %s %v", s, f)
	}
}

// DELETE /moviefile/{id} takes the movie's file to the holding folder only
// while the switch is on; the movie stays, without a file.
func TestDeleteMovieFile(t *testing.T) {
	r := newFileRig(t)
	rel := "Lab Movie (2024)/Lab Movie (2024) 1080p.mkv"
	f := r.file(r.lib.movieVer, rel, r.lib.slots["movie"])
	if st, _ := r.call("radarr", "DELETE", "moviefile/999999"); st != 404 {
		t.Fatalf("unknown: %d", st)
	}
	if st, b := r.call("radarr", "DELETE", "moviefile/"+itoa(f)); st != 409 || !strings.Contains(b, "Let these apps delete files") || !r.onDisk(r.lib.movieVer, rel) {
		t.Fatalf("switch off: %d %s", st, b)
	}
	r.on = true
	if st, b := r.call("radarr", "DELETE", "moviefile/"+itoa(f)); st != 200 || strings.TrimSpace(b) != "{}" {
		t.Fatalf("delete: %d %s", st, b)
	}
	if r.onDisk(r.lib.movieVer, rel) {
		t.Fatal("the file is still in place")
	}
	st, b := r.call("radarr", "GET", "movie/"+itoa(r.lib.movie))
	var m struct{ HasFile bool }
	if st != 200 || json.Unmarshal([]byte(b), &m) != nil || m.HasFile {
		t.Fatalf("movie after the delete: %d %s", st, b)
	}
	if st, _ := r.call("radarr", "GET", "moviefile/"+itoa(f)); st != 404 {
		t.Fatalf("the file is still listed: %d", st)
	}
	if st, _ := r.call("radarr", "DELETE", "moviefile/"+itoa(f)); st != 404 {
		t.Fatalf("again: %d", st)
	}
}

// With the owner's "turn Keep up to date off for deleted files" switch on,
// the deleted file's episodes stop being kept up to date, as Sonarr's
// unmonitor-deleted setting does; the episode of another file does not.
func TestDeleteEpisodeFileFollowsUnkeepSwitch(t *testing.T) {
	r := newFileRig(t)
	r.on = true
	r.exec(`INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
		VALUES ('where_files_go', 'unkeep_deleted_episodes', 'true', '2024-01-01T00:00:00Z', 'system', '2024-01-01T00:00:00Z', 'system')`)
	r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E01.mkv", r.lib.slots["e1"])
	two := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E02-E03.mkv", r.lib.slots["e2"], r.lib.slots["e3"])
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(two)); st != 200 {
		t.Fatalf("delete: %d %s", st, b)
	}
	_, b := r.call("sonarr", "GET", "episode?seriesId="+itoa(r.lib.show))
	var eps []struct {
		EpisodeNumber int
		Monitored     bool
	}
	if json.Unmarshal([]byte(b), &eps) != nil || len(eps) != 3 {
		t.Fatalf("episodes: %s", b)
	}
	for _, e := range eps {
		if e.Monitored != (e.EpisodeNumber == 1) {
			t.Fatalf("episode %d: %+v", e.EpisodeNumber, e)
		}
	}
}

// Hooks hear of a one-file delete as the old apps send it: Sonarr's
// EpisodeFileDelete and Radarr's MovieFileDelete carry the real file, where
// it was and where it went (recycleBinPath).
func TestDeleteFileHooks(t *testing.T) {
	r := newFileRig(t)
	r.on = true
	rc := newReceiver(t)
	on := func(m map[string]any) { m["onEpisodeFileDelete"], m["onMovieFileDelete"] = true, true }
	r.addHook("sonarr", "Sonarr hook", rc.srv.URL+"/sonarr", "s", on)
	r.addHook("radarr", "Radarr hook", rc.srv.URL+"/radarr", "s", on)
	tests := len(rc.got())
	s := r.sender(true)
	ep := r.file(r.lib.mainVer, "Lab Show/Season 1/Lab Show - S01E02-E03.mkv", r.lib.slots["e2"], r.lib.slots["e3"])
	mv := r.file(r.lib.movieVer, "Lab Movie (2024)/Lab Movie (2024) 1080p.mkv", r.lib.slots["movie"])
	if st, b := r.call("sonarr", "DELETE", "episodefile/"+itoa(ep)); st != 200 {
		t.Fatalf("episode file: %d %s", st, b)
	}
	s.wait()
	if st, b := r.call("radarr", "DELETE", "moviefile/"+itoa(mv)); st != 200 {
		t.Fatalf("movie file: %d %s", st, b)
	}
	s.wait()
	got := map[string]map[string]any{}
	for _, c := range rc.got()[tests:] {
		got[c.uri+" "+fmt.Sprint(c.body["eventType"])] = c.body
	}
	for k, want := range map[string]struct {
		key, rel string
		id       int64
	}{
		"/sonarr EpisodeFileDelete": {"episodeFile", "Season 1/Lab Show - S01E02-E03.mkv", ep},
		"/radarr MovieFileDelete":   {"movieFile", "Lab Movie (2024) 1080p.mkv", mv},
	} {
		b, ok := got[k]
		if !ok {
			t.Fatalf("no %s; got %v", k, got)
		}
		f, _ := b[want.key].(map[string]any)
		bin, _ := f["recycleBinPath"].(string)
		if int64(f["id"].(float64)) != want.id || f["relativePath"] != want.rel || !strings.Contains(bin, importer.HoldingDir) || b["deleteReason"] != "manual" {
			t.Fatalf("%s: %v", k, b)
		}
	}
	if eps, _ := got["/sonarr EpisodeFileDelete"]["episodes"].([]any); len(eps) != 2 {
		t.Fatalf("episodes: %v", got["/sonarr EpisodeFileDelete"]["episodes"])
	}
}

func TestDeleteFileAfterUnlink(t *testing.T) {
	for _, side := range []string{"sonarr", "radarr"} {
		for _, state := range []string{"missing", "present"} {
			t.Run(side+"/"+state, func(t *testing.T) {
				r := newFileRig(t)
				ver, slot, route := r.lib.mainVer, r.lib.slots["e1"], "episodefile/"
				if side == "radarr" {
					ver, slot, route = r.lib.movieVer, r.lib.slots["movie"], "moviefile/"
				}
				rel := "Title/video.mkv"
				id := r.file(ver, rel, slot)
				path := route + itoa(id)
				full := filepath.Join(r.root(ver), rel)
				r.exec("UPDATE files SET state = ? WHERE id = ?", state, id)
				r.exec("UPDATE slots SET good_enough = 1 WHERE id = ?", slot)
				if st, b := r.call(side, "GET", path); st != 200 {
					t.Fatalf("file lookup: %d %s", st, b)
				}
				if state == "missing" {
					if side == "radarr" {
						st, b := r.call(side, "GET", "movie/"+itoa(r.lib.movie))
						var m struct {
							MovieFileID int64
							HasFile     *bool
							SizeOnDisk  *int64
						}
						if st != 200 || json.Unmarshal([]byte(b), &m) != nil || m.MovieFileID != id || m.HasFile == nil || *m.HasFile || m.SizeOnDisk == nil || *m.SizeOnDisk != 0 {
							t.Fatalf("missing movie: %d %s", st, b)
						}
					}
					r.on = true
					if st, _ := r.call(side, "DELETE", path); st != 409 || !r.onDisk(ver, rel) {
						t.Fatalf("returned file: %d", st)
					}
				}
				if err := os.Remove(full); err != nil {
					t.Fatal(err)
				}
				r.on = false
				if st, _ := r.call(side, "DELETE", path); st != 409 {
					t.Fatalf("disabled: %d", st)
				}
				r.on = true
				r.exec("UPDATE files SET protected = 1 WHERE id = ?", id)
				if st, _ := r.call(side, "DELETE", path); st != 409 {
					t.Fatalf("protected: %d", st)
				}
				r.exec("UPDATE files SET protected = 0 WHERE id = ?", id)
				r.exec("UPDATE library_folders SET look_only = 1")
				if st, _ := r.call(side, "DELETE", path); st != 409 {
					t.Fatalf("look only: %d", st)
				}
				r.exec("UPDATE library_folders SET look_only = 0")
				if st, b := r.call(side, "DELETE", path); st != 200 {
					t.Fatalf("unlink: %d %s", st, b)
				}
				if s, f := r.slotFile(slot); s != "wanted" || f.Valid {
					t.Fatalf("slot: %s %v", s, f)
				}
				var good bool
				if err := r.st.Read().QueryRow("SELECT good_enough FROM slots WHERE id = ?", slot).Scan(&good); err != nil || good {
					t.Fatalf("cutoff: %v %v", good, err)
				}
				if st, _ := r.call(side, "GET", path); st != 404 {
					t.Fatalf("stale lookup: %d", st)
				}
				if _, err := os.Stat(filepath.Join(r.root(ver), importer.HoldingDir)); !os.IsNotExist(err) {
					t.Fatal("unexpected holding folder")
				}
			})
		}
	}
}
