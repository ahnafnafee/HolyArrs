package migrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// keptOut is a metadata server that keeps one movie out and logs each ask.
type keptOut struct {
	*metadata.Static
	mu   sync.Mutex
	asks []string
}

func (k *keptOut) Movie(ctx context.Context, id string) (metadata.Movie, error) {
	k.mu.Lock()
	k.asks = append(k.asks, id)
	k.mu.Unlock()
	if strings.Contains(id, "603") {
		return metadata.Movie{}, fmt.Errorf("TMDB: %w", metadata.ErrServiceBusy)
	}
	return k.Static.Movie(ctx, id)
}

// One movie the metadata server keeps out never holds back the ones
// after it. The import brings in the rest first, then waits once for the
// kept-out one, and the report keeps one line per title.
func TestMoveKeptOutTitleDoesNotHoldTheRest(t *testing.T) {
	l := newMoveLabWith(t, func(radarr, _, _ *Snapshot) {
		radarr.Titles = append(radarr.Titles, Title{SourceID: 2, Kind: "movie", Name: "Heat", Year: 1995, IDs: map[string]string{"tmdb": "949"}, Path: "/movies/Heat (1995)", ProfileID: 2})
	})
	heat := filepath.Join(l.movies, "Heat (1995)", "Heat.1995.1080p.mkv")
	if err := os.MkdirAll(filepath.Dir(heat), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(heat, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	md := &keptOut{Static: &metadata.Static{Movies: []metadata.Movie{
		{Name: "The Matrix", Year: 1999, IDs: map[string]string{"tmdb": "603"}},
		{Name: "Heat", Year: 1995, IDs: map[string]string{"tmdb": "949"}},
	}}}
	l.mv.Library.Metadata = md

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waits, heatInFirst := 0, false
	// The first wait ends the import: by then Heat must be in already.
	ctx = library.WithAdoptWait(ctx, func(left int, _ time.Duration) {
		waits++
		if waits == 1 {
			heatInFirst = l.count(t, "SELECT COUNT(*) FROM titles WHERE name = 'Heat'") == 1
			if left != 1 {
				t.Errorf("titles left waiting = %d, want 1", left)
			}
		}
		cancel()
	})
	by := domain.Actor{Kind: "user", ID: 1}
	ch := Choices{PathRules: l.rules, People: l.people}
	p := l.plan(t)
	mv, err := l.mv.Start(context.Background(), l.snaps, ch, PlanHash(p), by)
	if err != nil {
		t.Fatal(err)
	}
	rep := l.mv.Run(ctx, mv.ID, p, false, by, nil)

	if !heatInFirst {
		t.Fatal("Heat was not brought in before the import waited on The Matrix")
	}
	if waits == 0 {
		t.Fatal("the kept-out movie was never waited on")
	}
	seen := map[string]int{}
	for _, ln := range rep.Lines {
		if ln.Name == "Heat" || ln.Name == "The Matrix" {
			seen[ln.Name]++
		}
	}
	for name, n := range seen {
		if n != 1 {
			t.Errorf("%s has %d report lines, want 1", name, n)
		}
	}
	for _, ln := range rep.Lines {
		if ln.Name == "The Matrix" && ln.Result != ResFailed {
			t.Errorf("The Matrix = %s, want failed", ln.Result)
		}
		if ln.Name == "Heat" && ln.Result != ResAdopted {
			t.Errorf("Heat = %s (%s), want adopted", ln.Result, ln.Detail)
		}
	}
	if got := l.count(t, "SELECT COUNT(*) FROM titles WHERE name = 'The Matrix'"); got != 0 {
		t.Fatalf("The Matrix came in as %d titles, want 0 (no wanted copy without its files)", got)
	}
}
