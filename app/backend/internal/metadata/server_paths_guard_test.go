package metadata

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The metadata server answers only under /metadata/v1/: anything else is a
// 404 (1.4.7 showed "Metadata server is down" because the health check
// asked /readyz at the root). These guards fail when any request to the
// server, the health check included, is written outside /metadata/v1/.

const serverRoot = "/metadata/v1/"

// serverHelpers take a path and add it to the server's address.
var serverHelpers = map[string]bool{"get": true, "musicGet": true, "extra": true, "wikiGet": true, "wikiEntity": true}

// Every address built on the server's origin in this package's code starts
// with /metadata/v1/: base + "...", Base() + "...", the path helpers, and
// no old /v1/, /metadata/ (without v1) or root health path anywhere.
func TestServerPathsStayUnderMetadataV1(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		lit := func(e ast.Expr) (string, bool) {
			b, ok := e.(*ast.BasicLit)
			if !ok || b.Kind != token.STRING {
				return "", false
			}
			s, err := strconv.Unquote(b.Value)
			return s, err == nil
		}
		bad := func(n ast.Node, s, why string) {
			t.Errorf("%s: %q %s; the server answers only under %s", fset.Position(n.Pos()), s, why, serverRoot)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				// No old form anywhere, whatever builds it.
				if s, ok := lit(n); ok && (strings.HasPrefix(s, "/v1/") || s == "/v1" || s == "/readyz" || s == "/healthz" ||
					strings.HasPrefix(s, "/metadata/") && !strings.HasPrefix(s, serverRoot)) {
					bad(n, s, "is an old or root server path")
				}
			case *ast.BinaryExpr:
				if n.Op != token.ADD || !onServer(n.X) {
					return true
				}
				checked++
				if s, ok := lit(n.Y); ok {
					if !strings.HasPrefix(s, serverRoot) {
						bad(n, s, "is added to the server's address")
					}
				} else if id, ok := n.Y.(*ast.Ident); !ok || !slices.Contains([]string{"path", "TMDBPath", "BatchTMDBPath"}, id.Name) {
					t.Errorf("%s: the server's address gets a path this guard cannot check", fset.Position(n.Pos()))
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || !serverHelpers[sel.Sel.Name] || len(n.Args) < 2 {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "s" && id.Name != "h" {
					return true
				}
				// The path is the helper's second argument (after ctx).
				if s, ok := lit(n.Args[1]); ok && strings.HasPrefix(s, "/") {
					checked++
					if !strings.HasPrefix(s, serverRoot) {
						bad(n, s, "goes to a server helper")
					}
				}
			}
			return true
		})
	}
	// Guard the guard: it must have found the server's addresses.
	if checked < 30 {
		t.Fatalf("only %d server addresses found; the guard no longer sees them", checked)
	}
	for _, p := range append([]string{TMDBPath, BatchTMDBPath}, pictureRoots...) {
		if !strings.HasPrefix(p, serverRoot) {
			t.Errorf("%q is outside %s", p, serverRoot)
		}
	}
	for _, e := range extraPaths {
		if !strings.HasPrefix(e.path, serverRoot) {
			t.Errorf("extras path %q is outside %s", e.path, serverRoot)
		}
	}
	for _, p := range addressPaths {
		// Cloudflare answers its trace itself, before the server.
		if p != "/cdn-cgi/trace" && !strings.HasPrefix(p, serverRoot) {
			t.Errorf("address check %q is outside %s", p, serverRoot)
		}
	}
}

// onServer says e is the server's origin: x.base or x.Base().
func onServer(e ast.Expr) bool {
	for {
		b, ok := e.(*ast.BinaryExpr)
		if !ok {
			break
		}
		e = b.Y
	}
	switch e := e.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name == "base"
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "Base" && len(e.Args) == 0
	}
	return false
}

// A live server answers every call the app sends: the sign-up, the health
// check and the reads. Each must ask under /metadata/v1/.
func TestServerCallsAskUnderMetadataV1(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	s := testService(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.Path)
		mu.Unlock()
		if !strings.HasPrefix(r.URL.Path, serverRoot) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	ctx := context.Background()
	if !(&Health{Service: s}).Up(ctx) {
		t.Error("health: server seen as down")
	}
	_, _ = s.register(ctx)
	_, _ = s.Control(ctx)
	_, _ = s.search(ctx, "tmdb", "movie", "dune", 1, 5)
	_, _ = s.Art(ctx, "movie", "603")
	_, _ = s.Ratings(ctx, "movie", "603")
	_, _ = s.TrailerPick(ctx, "movie", "603", "en")
	_, _ = s.WikiTitle(ctx, "movie", "603")
	_, _ = s.AwardWinners(ctx, "movie")
	_, _ = s.AnimeMap(ctx, "tmdb", "1")
	_, _ = s.ServiceTop(ctx, "US")
	_, _ = s.MusicSuggest(ctx, "abba")
	_, _ = s.MusicTopSongs(ctx, "d87e52c5-bb8d-4da8-b941-9f4928627dc8")
	_, _ = s.MusicSimilar(ctx, "d87e52c5-bb8d-4da8-b941-9f4928627dc8")
	_, _, _ = s.MusicPools(ctx, "")
	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 10 {
		t.Fatalf("only %d calls reached the server: %v", len(seen), seen)
	}
	for _, p := range seen {
		if !strings.HasPrefix(p, serverRoot) {
			t.Errorf("asked %s, outside %s", p, serverRoot)
		}
	}
}
