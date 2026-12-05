package discover

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// spanishText keeps a Spanish name for every title, and a synopsis for id "8".
type spanishText struct{ *metadata.Static }

func (spanishText) KeptText(_ context.Context, _, id, lang string) (metadata.TitleText, bool) {
	if lang != "es" {
		return metadata.TitleText{}, true
	}
	if id == "missing" {
		return metadata.TitleText{}, false
	}
	x := metadata.TitleText{Name: "Título " + id}
	if id == "8" {
		x.Overview = "Historia 8"
	}
	return x, true
}

// batchSpanishText records batch calls and answers kept Spanish texts.
type batchSpanishText struct {
	spanishText
	calls int
	refs  [][2]string
}

func (b *batchSpanishText) KeptTexts(_ context.Context, refs [][2]string, lang string) map[[2]string]metadata.TitleText {
	b.calls++
	b.refs = append([][2]string(nil), refs...)
	if lang != "es" {
		return nil
	}
	out := map[[2]string]metadata.TitleText{}
	for _, ref := range refs {
		if x, ok := b.KeptText(context.Background(), ref[0], ref[1], lang); ok {
			out[ref] = x
		}
	}
	return out
}

// Browse grids and the New & Popular day rail show names in the person's
// language, like every other Explore row.
func TestRowsTextInPersonsLanguage(t *testing.T) {
	h := &Handlers{Metadata: spanishText{metadata.Lab()}}
	r := httptest.NewRequest("GET", "/api/v1/explore/browse/category", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	views := []ExploreRowView{{Items: []ItemView{{DiscoverItem: metadata.DiscoverItem{Kind: "movie", TMDBID: "7", Name: "Seven"}}}}}
	h.rowsText(r, views)
	if got := views[0].Items[0].Name; got != "Título 7" {
		t.Fatalf("name %q", got)
	}
}

// The Library list and a title's own route show names in the person's
// language, like Explore cards.
func TestFillTitleViewInPersonsLanguage(t *testing.T) {
	p := spanishText{metadata.Lab()}
	r := httptest.NewRequest("GET", "/api/v1/titles?grid=1", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	// Empty translated overview keeps English; non-empty overview replaces it.
	v := TitleView{Kind: "movie", Name: "Seven", Overview: strPtr("English story")}
	FillTitleView(r, p, &v, "7")
	if v.Name != "Título 7" || v.Overview == nil || *v.Overview != "English story" {
		t.Fatalf("Spanish Library title %+v", v)
	}
	vFull := TitleView{Kind: "show", Name: "Eight", Overview: strPtr("English story")}
	FillTitleView(r, p, &vFull, "8")
	if vFull.Name != "Título 8" || vFull.Overview == nil || *vFull.Overview != "Historia 8" {
		t.Fatalf("Spanish Library show with overview %+v", vFull)
	}
	// Artists, untrusted/empty TMDB ids, missing kept text and English stay unchanged.
	artist := TitleView{Kind: "artist", Name: "Band"}
	FillTitleView(r, p, &artist, "7")
	if artist.Name != "Band" {
		t.Fatalf("artist changed %q", artist.Name)
	}
	noID := TitleView{Kind: "movie", Name: "NoID"}
	FillTitleView(r, p, &noID, "")
	if noID.Name != "NoID" {
		t.Fatalf("empty tmdbID changed %q", noID.Name)
	}
	miss := TitleView{Kind: "movie", Name: "Miss"}
	FillTitleView(r, p, &miss, "missing")
	if miss.Name != "Miss" {
		t.Fatalf("missing text changed %q", miss.Name)
	}
	en := httptest.NewRequest("GET", "/api/v1/titles?grid=1", nil)
	v2 := TitleView{Kind: "movie", Name: "Seven"}
	FillTitleView(en, p, &v2, "7")
	if v2.Name != "Seven" {
		t.Fatalf("English Library title %q", v2.Name)
	}
}

func TestTitleTextFillerBatch(t *testing.T) {
	ts := []mediafiles.Title{
		{Kind: "movie", SourceIDs: map[string]string{"tmdb": "7"}},
		{Kind: "show", SourceIDs: map[string]string{"tmdb": "8", "tvdb": "99"}},
		// Untrusted show TMDB id (equals TVDB id) and artists are skipped.
		{Kind: "show", SourceIDs: map[string]string{"tmdb": "55", "tvdb": "55"}},
		{Kind: "artist", SourceIDs: map[string]string{"musicbrainz": "mb-1"}},
	}
	bp := &batchSpanishText{spanishText: spanishText{metadata.Lab()}}
	r := httptest.NewRequest("GET", "/api/v1/titles?grid=1", nil)
	r.Header.Set("X-HolyArrs-Language", "es")
	fill := TitleTextFiller(r, bp, ts)
	if bp.calls != 1 || len(bp.refs) != 2 {
		t.Fatalf("batch calls=%d refs=%+v, want 1 call with 2 trusted refs", bp.calls, bp.refs)
	}
	v1 := TitleView{Kind: "movie", Name: "Seven"}
	v2 := TitleView{Kind: "show", Name: "Eight", Overview: strPtr("English")}
	v3 := TitleView{Kind: "show", Name: "Untrusted"}
	fill(&v1, ts[0].TrustedTMDB())
	fill(&v2, ts[1].TrustedTMDB())
	fill(&v3, ts[2].TrustedTMDB())
	if v1.Name != "Título 7" || v2.Name != "Título 8" || v2.Overview == nil || *v2.Overview != "Historia 8" || v3.Name != "Untrusted" {
		t.Fatalf("batch filled: %+v %+v %+v", v1, v2, v3)
	}
	// English never triggers a batch lookup.
	en := httptest.NewRequest("GET", "/api/v1/titles?grid=1", nil)
	bp2 := &batchSpanishText{spanishText: spanishText{metadata.Lab()}}
	fillEn := TitleTextFiller(en, bp2, ts)
	v4 := TitleView{Kind: "movie", Name: "Seven"}
	fillEn(&v4, "7")
	if bp2.calls != 0 || v4.Name != "Seven" {
		t.Fatalf("English batch: calls=%d name=%q", bp2.calls, v4.Name)
	}
	// Plain Texter without BatchTexter still works.
	plainFill := TitleTextFiller(r, spanishText{metadata.Lab()}, ts)
	v5 := TitleView{Kind: "movie", Name: "Seven"}
	plainFill(&v5, "7")
	if v5.Name != "Título 7" {
		t.Fatalf("plain texter filler %q", v5.Name)
	}
}

func strPtr(s string) *string { return &s }
