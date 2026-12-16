package sources

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func explainDetails(t *testing.T, db database.Lister, query string, args ...any) string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("explain %q: %v", query, err)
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
	return strings.Join(lines, " | ")
}

func TestTurnedDownListUsesPartialIndex(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/feed")
	where, args, order := listReleasesQuery("turned_down")

	countPlan := explainDetails(t, f.s.Read(), "SELECT count(*) FROM releases WHERE "+where, args...)
	if !strings.Contains(countPlan, "releases_turned_down") {
		t.Fatalf("expected turned-down count to use releases_turned_down, got: %s", countPlan)
	}

	pagePlan := explainDetails(t, f.s.Read(),
		"SELECT id FROM releases WHERE "+where+" ORDER BY "+order+" LIMIT ? OFFSET ?",
		append(args, 50, 0)...,
	)
	if !strings.Contains(pagePlan, "releases_turned_down") {
		t.Fatalf("expected turned-down page to use releases_turned_down, got: %s", pagePlan)
	}
	if strings.Contains(pagePlan, "USE TEMP B-TREE FOR ORDER BY") {
		t.Fatalf("expected turned-down page to avoid temp B-tree sort, got: %s", pagePlan)
	}
}

type countCatalog struct {
	rigCatalog
	epCalls    int
	albumCalls int
}

func (c *countCatalog) EpisodeLabels(_ context.Context, ids []int64) string {
	c.epCalls++
	if len(ids) == 0 {
		return ""
	}
	return "S01E01"
}

func (c *countCatalog) AlbumLabels(_ context.Context, ids []int64) string {
	c.albumCalls++
	if len(ids) == 0 {
		return ""
	}
	return "Album"
}

func TestHandlersNamedSkipsIrrelevantLabelsAndBatches(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/feed")
	ctx := context.Background()
	cat := &countCatalog{}
	h := &Handlers{Store: f.s, Catalog: cat}

	slotID := f.slotID
	sn, err := mediafiles.SlotNamesBatch(ctx, f.s.Read(), []int64{slotID})
	if err != nil {
		t.Fatal(err)
	}
	if sn[slotID].Kind != "movie" {
		t.Fatalf("expected seeded slot kind movie, got %q", sn[slotID].Kind)
	}

	vs := []ReleaseView{{
		SourceID: f.srcID,
		SlotID:   &slotID,
		SlotIDs:  []int64{slotID},
	}}
	h.named(ctx, vs)

	if vs[0].SourceName == "" || vs[0].TitleID == nil || vs[0].TitleName == "" {
		t.Fatalf("expected SourceName/TitleID/TitleName to be filled: %+v", vs[0])
	}
	if cat.epCalls != 0 || cat.albumCalls != 0 {
		t.Fatalf("expected movie release to skip EpisodeLabels and AlbumLabels, got ep=%d album=%d", cat.epCalls, cat.albumCalls)
	}
}

// esNames keeps a Spanish name for every title.
type esNames struct{ *metadata.Static }

func (esNames) KeptText(_ context.Context, _, _, lang string) (metadata.TitleText, bool) {
	return metadata.TitleText{Name: "Título"}, lang == "es"
}

// The Held and Turned down lists name titles in the page's language (#2053).
func TestListedReleasesInPageLanguage(t *testing.T) {
	f := seed(t, "http://127.0.0.1:1/feed")
	ctx := context.Background()
	if err := f.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE titles SET source_ids = '{"tmdb":"101"}'`); err != nil {
			return err
		}
		_, err := database.Insert(tx, "releases", &domain.Release{SourceID: f.srcID, Name: "Dune.1080p-G", LinkRef: "x", Protocol: "torrent", Flags: []string{},
			Parsed: map[string]any{}, MatchedSlotIDs: []int64{f.slotID}, Verdict: map[string]any{}, FoundBy: "feed", State: "turned_down"}, domain.System)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h := &Handlers{Store: f.s, Catalog: rigCatalog{}, Metadata: esNames{metadata.Lab()}, Search: func() *Searcher { return &Searcher{Store: f.s} }}
	for lang, want := range map[string]string{"es": `"title_name":"Título"`, "en": `"title_name":"Dune`} {
		r := httptest.NewRequest("GET", "/api/v1/turned-down", nil)
		r.Header.Set("X-HolyArrs-Language", lang)
		w := httptest.NewRecorder()
		h.listState("turned_down")(w, r)
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s: %s", lang, w.Body.String())
		}
	}
}
