package mediafiles

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Saved trailers: when turned on for movies or shows, each title with files
// gets its trailer beside it, named as Plex, Jellyfin and Emby read them: a
// movie's "<file name>-trailer.mp4" next to the movie, a show's in its
// Trailers folder. A title page can ask for one at any time.

const (
	KindSaveTrailer = "save_trailer"

	trailerGroup     = "this_app"
	trailerEvery     = 15 * time.Minute
	trailerFirstWait = 3 * time.Minute
	trailerPerPass   = 10
)

// TrailerSettings is what Settings keeps for saved trailers.
type TrailerSettings struct {
	Movies bool `json:"movies"`
	Shows  bool `json:"shows"`
	// Quality is the largest picture: 720, 1080 or 2160 (4K).
	Quality int `json:"quality"`
	// Language is the sound's two-letter language, "" for each title's
	// original language.
	Language string `json:"language"`
}

// TrailerSaver finds and writes trailers.
type TrailerSaver interface {
	Save(ctx context.Context, kind, id, lang string, maxHeight int, dest string) (metadata.SavedTrailer, error)
}

// SavedTrailers saves trailers beside titles; one at a time per title.
type SavedTrailers struct {
	Store  *database.Store
	Source TrailerSaver
	// KindOn says whether movies or shows are turned on in Parts.
	KindOn func(kind string) bool

	mu     sync.Mutex
	saving map[int64]chan struct{}
}

// ReadTrailerSettings reads the settings; saving is off until turned on.
func ReadTrailerSettings(ctx context.Context, st *database.Store) TrailerSettings {
	get := func(key, def string) string { return database.SettingOr(ctx, st.Read(), trailerGroup, key, def) }
	s := TrailerSettings{Movies: get("trailers_movies", "") == "on", Shows: get("trailers_shows", "") == "on", Quality: 1080, Language: get("trailers_language", "")}
	switch get("trailers_quality", "") {
	case "720":
		s.Quality = 720
	case "2160":
		s.Quality = 2160
	}
	return s
}

var trailerLanguage = regexp.MustCompile(`^([a-z]{2})?$`)

// SaveTrailerSettings stores the settings.
func SaveTrailerSettings(ctx context.Context, st *database.Store, s TrailerSettings, by database.Actor) error {
	if s.Quality != 720 && s.Quality != 1080 && s.Quality != 2160 {
		return errors.New("quality must be 720, 1080 or 2160")
	}
	if !trailerLanguage.MatchString(s.Language) {
		return errors.New("language must be a two-letter code or empty")
	}
	onOff := map[bool]string{true: "on", false: "off"}
	return st.Write(ctx, func(tx *sql.Tx) error {
		for key, v := range map[string]string{"trailers_movies": onOff[s.Movies], "trailers_shows": onOff[s.Shows],
			"trailers_quality": strconv.Itoa(s.Quality), "trailers_language": s.Language} {
			if err := database.PutSetting(tx, trailerGroup, key, v, by, time.Now().UTC()); err != nil {
				return err
			}
		}
		return nil
	})
}

// Register adds the job a title page's button queues.
func (s *SavedTrailers) Register(q *jobs.Queue) {
	q.Handle(KindSaveTrailer, func(ctx context.Context, r *jobs.Run) error {
		if r.Job.Subject == nil {
			return errors.New("save_trailer needs a title")
		}
		// A failure is kept on the title's row and shown there; the button
		// is the retry.
		if err := s.save(ctx, r.Job.Subject.ID, true); err != nil {
			log.Printf("trailer for title %d: %v", r.Job.Subject.ID, err)
			r.SetResult(map[string]any{"error": err.Error()})
		}
		return nil
	})
}

// Loop saves the missing trailers, a few at a time.
func (s *SavedTrailers) Loop() jobs.Loop {
	return jobs.Loop{Name: "saved_trailers", Label: "Trailer downloads", Run: func(ctx context.Context) error {
		wait := trailerFirstWait
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(wait):
			}
			s.Pass(ctx)
			wait = trailerEvery
		}
	}}
}

// Pass saves up to trailerPerPass missing trailers of the kinds turned on.
func (s *SavedTrailers) Pass(ctx context.Context) {
	if parts.HandsOff(ctx, s.Store.Read()) {
		return
	}
	set := ReadTrailerSettings(ctx, s.Store)
	left := trailerPerPass
	for _, kind := range []string{"movie", "show"} {
		if (kind == "movie" && !set.Movies) || (kind == "show" && !set.Shows) || !s.KindOn(kind) || left == 0 {
			continue
		}
		ids, err := trailersWanted(ctx, s.Store.Read(), kind, left)
		if err != nil {
			log.Printf("trailer downloads: %v", err)
			return
		}
		left -= len(ids)
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			if err := s.save(ctx, id, false); err != nil {
				// Not this title's fault (YouTube or the metadata server
				// did not answer): the next pass tries again.
				log.Printf("trailer downloads: title %d: %v", id, err)
				return
			}
		}
	}
}

// save writes one title's trailer and keeps what came of it. asked is a
// person's button: it replaces the saved one. The error is one the title's
// row does not explain, or a failure the person should read in the log.
func (s *SavedTrailers) save(ctx context.Context, titleID int64, asked bool) error {
	for {
		s.mu.Lock()
		if ch, busy := s.saving[titleID]; busy {
			s.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if s.saving == nil {
			s.saving = map[int64]chan struct{}{}
		}
		ch := make(chan struct{})
		s.saving[titleID] = ch
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.saving, titleID)
			close(ch)
			s.mu.Unlock()
		}()
		break
	}
	t, ok, err := readTrailerTitle(ctx, s.Store.Read(), titleID)
	if err != nil {
		return err
	}
	old, _, err := readSavedTrailer(ctx, s.Store.Read(), titleID)
	if err != nil {
		return err
	}
	if !ok {
		old.State = "failed"
		return writeSavedTrailer(ctx, s.Store, titleID, old)
	}
	// Only a saved row has a size: that file is HolyArrs' own.
	ours := old.Size > 0 && old.Path != ""
	dest := trailerPath(t)
	if !asked {
		if found := findTrailer(t); found != "" {
			return writeSavedTrailer(ctx, s.Store, titleID, savedTrailer{State: "present", Path: found})
		}
	}
	// Someone else's file under the name HolyArrs would use is never replaced.
	if st, err := os.Lstat(dest); err == nil && !(ours && old.Path == dest && st.Size() == old.Size) {
		return writeSavedTrailer(ctx, s.Store, titleID, savedTrailer{State: "present", Path: dest})
	}
	set := ReadTrailerSettings(ctx, s.Store)
	lang := set.Language
	if lang == "" {
		if lang = t.Language; len(lang) != 2 {
			lang = "en"
		}
	}
	// The movie or show must really be there: an unmounted share would
	// otherwise get its folders made again on the disk underneath.
	_, err = os.Stat(t.Video)
	if err == nil && t.Kind == "show" {
		if err = os.Mkdir(filepath.Dir(dest), 0o777); errors.Is(err, fs.ErrExist) {
			err = nil
		}
	}
	if err != nil {
		log.Printf("trailer downloads: title %d: %v", titleID, err)
		old.State = "failed"
		return writeSavedTrailer(ctx, s.Store, titleID, old)
	}
	got, err := s.Source.Save(ctx, t.Kind, t.TMDB, lang, set.Quality, dest)
	switch {
	case err == nil:
		// Deleted from the Library while the file was on the way.
		if _, still, serr := readTrailerTitle(ctx, s.Store.Read(), titleID); serr == nil && !still {
			_ = os.Remove(dest)
			if t.Kind == "show" {
				_ = os.Remove(filepath.Dir(dest)) // only an empty one goes
			}
			return forgetSavedTrailer(ctx, s.Store, titleID)
		}
		// Ours from before, under an earlier file name, is not kept twice.
		if ours && old.Path != dest {
			removeOwn(old.Path, old.Size)
		}
		saved := savedTrailer{State: "saved", Path: dest, Key: got.Key, Height: got.Height}
		if st, err := os.Stat(dest); err == nil {
			saved.Size = st.Size()
		}
		return writeSavedTrailer(ctx, s.Store, titleID, saved)
	}
	if t.Kind == "show" {
		_ = os.Remove(filepath.Dir(dest)) // only an empty one goes
	}
	// The one saved before is still there after a failed re-download.
	keep := savedTrailer{State: "failed"}
	if ours {
		keep = old
		keep.State = "saved"
	}
	switch {
	case errors.Is(err, metadata.ErrNoTrailer):
		if !ours {
			keep.State = "none"
		}
		return writeSavedTrailer(ctx, s.Store, titleID, keep)
	case errors.Is(err, metadata.ErrNoStream):
		// This title's own trouble: it rests, the others go on.
		log.Printf("trailer downloads: title %d: %v", titleID, err)
		return writeSavedTrailer(ctx, s.Store, titleID, keep)
	}
	if _, disk := errors.AsType[*fs.PathError](err); disk && !asked {
		// This title's folder (read only, full): the others go on.
		log.Printf("trailer downloads: title %d: %v", titleID, err)
		return writeSavedTrailer(ctx, s.Store, titleID, keep)
	}
	if !asked {
		// No answer from outside: no row, so a later pass asks again.
		return err
	}
	return errors.Join(err, writeSavedTrailer(ctx, s.Store, titleID, keep))
}

// trailerPath is where a title's trailer goes.
func trailerPath(t trailerTitle) string {
	if t.Kind == "show" {
		return filepath.Join(t.Folder, "Trailers", safeName(t.Name)+".mp4")
	}
	base := filepath.Base(t.Video)
	return filepath.Join(filepath.Dir(t.Video), strings.TrimSuffix(base, filepath.Ext(base))+"-trailer.mp4")
}

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func safeName(s string) string {
	s = strings.Trim(strings.Join(strings.Fields(unsafeName.ReplaceAllString(s, " ")), " "), " .")
	if len(s) > 150 {
		s = strings.ToValidUTF8(s[:150], "")
	}
	if s == "" {
		return "Trailer"
	}
	return s
}

var trailerVideo = map[string]bool{".mp4": true, ".mkv": true, ".mov": true, ".m4v": true, ".avi": true, ".webm": true, ".ts": true, ".wmv": true}

// findTrailer answers a trailer already beside the title ("" for none), so
// one put there by hand or by another app is left alone.
func findTrailer(t trailerTitle) string {
	dir := t.Folder
	if dir == "" {
		dir = filepath.Dir(t.Video)
	}
	mine := strings.TrimSuffix(filepath.Base(trailerPath(t)), ".mp4")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			// A loose movie shares its folder with other movies.
			if t.Folder == "" || !(strings.EqualFold(name, "trailers") || strings.EqualFold(name, "trailer")) {
				continue
			}
			inside, _ := os.ReadDir(filepath.Join(dir, name))
			for _, v := range inside {
				if !v.IsDir() && !strings.HasPrefix(v.Name(), ".") && trailerVideo[strings.ToLower(filepath.Ext(v.Name()))] {
					return filepath.Join(dir, name, v.Name())
				}
			}
			continue
		}
		ext := filepath.Ext(name)
		if strings.HasPrefix(name, ".") || !trailerVideo[strings.ToLower(ext)] {
			continue
		}
		base := strings.TrimSuffix(name, ext)
		low := strings.ToLower(base)
		marked := low == "trailer" || strings.HasSuffix(low, "-trailer") || strings.HasSuffix(low, " trailer") ||
			strings.HasSuffix(low, ".trailer") || strings.HasSuffix(low, "_trailer")
		if base == mine || (t.Folder != "" && marked && filepath.Join(dir, name) != t.Video) {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

// DropSavedTrailer deletes the trailer HolyArrs saved for a title that is
// being removed with its files, and its then empty Trailers folder. One
// that was there before stays. The title's row is forgotten either way.
func DropSavedTrailer(ctx context.Context, st *database.Store, titleID int64) {
	s, ok, err := readSavedTrailer(ctx, st.Read(), titleID)
	if err != nil || !ok {
		return
	}
	if s.Size > 0 && s.Path != "" {
		roots, folders, err := writableFolders(ctx, st.Read(), titleID)
		if err != nil {
			log.Printf("trailer downloads: title %d: %v", titleID, err)
		}
		var paths []string
		for _, root := range roots {
			if strings.HasPrefix(s.Path, root+string(filepath.Separator)) {
				paths = append(paths, s.Path)
				break
			}
		}
		// A renamed folder carried the trailer along: look for it by name there.
		for _, dir := range folders {
			if strings.EqualFold(filepath.Base(filepath.Dir(s.Path)), "trailers") {
				dir = filepath.Join(dir, "Trailers")
			}
			paths = append(paths, filepath.Join(dir, filepath.Base(s.Path)))
		}
		for _, p := range paths {
			if removeOwn(p, s.Size) && strings.EqualFold(filepath.Base(filepath.Dir(p)), "trailers") {
				_ = os.Remove(filepath.Dir(p)) // only an empty one goes
			}
		}
	}
	if err := forgetSavedTrailer(ctx, st, titleID); err != nil {
		log.Printf("trailer downloads: title %d: %v", titleID, err)
	}
}

// removeOwn deletes path only while it is still the file HolyArrs wrote, so
// one someone put there under the same name stays.
func removeOwn(path string, size int64) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() == size && os.Remove(path) == nil
}
