package requests

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func rulesNamed(t *testing.T, r *rig, where string) int64 {
	t.Helper()
	var id int64
	if err := r.st.Read().QueryRow("SELECT id FROM pick_rules WHERE " + where + " LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// With Also keep a 4K copy on, one plain ask adds both copies of a new movie
// and show; anime set to Never gets one copy on its own quality, and its 4K
// ask is put on the Standard line.
func TestApproveKeepsBothCopies(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	fourKFolder := personFolder(t, r, "movie", "Movies 4K")
	fourK := rulesNamed(t, r, "name = '4K'")
	other := rulesNamed(t, r, "name != '4K' AND kinds NOT LIKE '%music%' ORDER BY id DESC")
	defs := library.TitleDefaults{Movie: library.KindDefaults{FourK: true, FourKLibraryFolderID: fourKFolder}, Show: library.KindDefaults{FourK: true}}
	if err := library.SetTitleDefaults(ctx, r.st, defs, []string{"movie_four_k", "movie_four_k_library_folder_id", "show_four_k"}, domain.System); err != nil {
		t.Fatal(err)
	}
	approve := func(res Result, err error) int64 {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		a := res.Ask
		if a.State == domain.AskAsked {
			if a, err = r.svc.Approve(ctx, a.ID, r.luis, ApproveOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		return *a.TitleID
	}
	got := copies(t, r, approve(r.svc.Ask(ctx, r.ana, "900002")))
	if len(got) != 2 || got[1].folder != fourKFolder || got[1].rules != fourK {
		t.Fatalf("movie copies %+v", got)
	}
	if got := copies(t, r, approve(r.svc.AskShow(ctx, r.ana, "tmdb:100", nil))); len(got) != 2 {
		t.Fatalf("show copies %+v", got)
	}

	md := r.svc.Metadata.(*metadata.Static)
	m := movie("Paper Garden", 2024, "900011")
	m.Genres, m.OriginalLanguage = []string{"Animation"}, "ja"
	md.Movies = append(md.Movies, m)
	set, err := ReadSettings(ctx, r.st.Read())
	if err != nil {
		t.Fatal(err)
	}
	set.AnimePickRulesID, set.AnimeFourK = other, FourKOff
	if err := SaveSettings(ctx, r.st, set, domain.System); err != nil {
		t.Fatal(err)
	}
	res, err := r.svc.Ask4K(ctx, r.bo, "900011")
	if err != nil {
		t.Fatal(err)
	}
	if res.Ask.FourK {
		t.Fatalf("anime 4K ask stayed 4K: %+v", res.Ask)
	}
	got = copies(t, r, approve(res, err))
	if len(got) != 1 || got[0].rules != other {
		t.Fatalf("anime copies %+v, want one on %d", got, other)
	}
}
