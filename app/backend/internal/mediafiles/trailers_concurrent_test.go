package mediafiles

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

type barrierTrailers struct {
	mu      sync.Mutex
	entered int
	both    chan struct{}
}

func (b *barrierTrailers) Save(_ context.Context, _, _, _ string, height int, dest string) (metadata.SavedTrailer, error) {
	b.mu.Lock()
	b.entered++
	if b.entered == 2 {
		close(b.both)
	}
	b.mu.Unlock()
	select {
	case <-b.both:
	case <-time.After(2 * time.Second):
		return metadata.SavedTrailer{}, context.DeadlineExceeded
	}
	return metadata.SavedTrailer{Key: "abcdefghijk", Height: height}, os.WriteFile(dest, []byte("mp4"), 0o644)
}

func TestSavedTrailersDifferentTitlesRunConcurrently(t *testing.T) {
	ctx := context.Background()
	st, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	root := t.TempDir()
	const who = "'now', 'test', 'now', 'test'"
	const stamps = "created_at, created_by, updated_at, updated_by"
	add := func(name string) int64 {
		var id int64
		if err := st.Write(ctx, func(tx *sql.Tx) error {
			res, err := tx.Exec("INSERT INTO library_folders ("+stamps+", path, kind, label) VALUES ("+who+", ?, 'movie', ?)", filepath.Join(root, name), name)
			if err != nil {
				return err
			}
			lf, _ := res.LastInsertId()
			res, err = tx.Exec("INSERT INTO titles ("+stamps+", kind, name, sort_name, metadata_source, source_ids, original_language, why_added) VALUES ("+who+", 'movie', ?, ?, 'tmdb', '{\"tmdb\":\"11\"}', 'en', 'by_hand')", name, name)
			if err != nil {
				return err
			}
			id, _ = res.LastInsertId()
			res, err = tx.Exec("INSERT INTO versions ("+stamps+", title_id, label, pick_rules_id, library_folder_id, folder_name, is_main) VALUES ("+who+", ?, 'Main', (SELECT min(id) FROM pick_rules), ?, ?, 1)", id, lf, name)
			if err != nil {
				return err
			}
			v, _ := res.LastInsertId()
			_, err = tx.Exec("INSERT INTO files ("+stamps+", version_id, relative_path, added_at, origin, placed_by) VALUES ("+who+", ?, ?, 'now', 'imported', 'move')", v, name+"/"+name+".mkv")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		full := filepath.Join(root, name, name, name+".mkv")
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return id
	}
	id1, id2 := add("One"), add("Two")
	svc := &SavedTrailers{Store: st, Source: &barrierTrailers{both: make(chan struct{})}}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, id := range []int64{id1, id2} {
		wg.Add(1)
		go func(idx int, tid int64) {
			defer wg.Done()
			errs[idx] = svc.save(ctx, tid, false)
		}(i, id)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("title %d save failed: %v", i, err)
		}
	}
}
