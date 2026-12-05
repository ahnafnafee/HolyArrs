package requests

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// ownOn seeds a media server named name that holds refs (kind|ref) in a
// library counted as owned, as its scheduled read would.
func ownOn(t *testing.T, r *rig, name string, refs ...[2]string) {
	t.Helper()
	err := r.st.Write(context.Background(), func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO media_servers(created_at, created_by, updated_at, updated_by, name, kind, url) VALUES ('a', '{}', 'a', '{}', ?, 'plex', 'http://plex.lan:32400')`, name)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		for i, ref := range refs {
			if _, err := tx.Exec(`INSERT INTO media_server_owned(media_server_id, kind, ref, item, read_at) VALUES (?, ?, ?, ?, 'a')`, id, ref[0], ref[1], i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A movie on a media server whose library counts as owned is not asked for
// again: the ask says where it already is. A 4K ask still goes through.
func TestAskOwnedMovie(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	ownOn(t, r, "Debrid Plex", [2]string{"movie", "tmdb:693134"})
	_, err := r.svc.Ask(ctx, r.ana, "693134")
	var in *InLibraryError
	if !errors.As(err, &in) || in.Server != "Debrid Plex" || !in.Ready || in.TitleID != 0 {
		t.Fatalf("owned movie asked: %v %+v", err, in)
	}
	if want := "this movie is already on Debrid Plex, ready to watch"; err.Error() != want {
		t.Fatalf("words %q", err.Error())
	}
	if _, err := r.svc.Ask4K(ctx, r.ana, "693134"); err != nil {
		t.Fatalf("a 4K ask for an owned movie: %v", err)
	}
	if _, err := r.svc.Ask(ctx, r.ana, "900002"); err != nil {
		t.Fatalf("a movie not owned: %v", err)
	}
}

// A whole-show ask for a show owned on a media server says it is there;
// picked seasons and future seasons still go through, since the server may
// lack them.
func TestAskOwnedShow(t *testing.T) {
	r := showRig(t)
	ctx := context.Background()
	ownOn(t, r, "Jelly", [2]string{"show", "tvdb:200"})
	_, err := r.svc.AskShow(ctx, r.ana, "tmdb:100", nil)
	var in *InLibraryError
	if !errors.As(err, &in) || in.Server != "Jelly" || !in.Show {
		t.Fatalf("owned show asked whole: %v", err)
	}
	if want := "this show is already on Jelly, ready to watch"; err.Error() != want {
		t.Fatalf("words %q", err.Error())
	}
	if _, err := r.svc.AskShow(ctx, r.ana, "tmdb:100", []int{2}); err != nil {
		t.Fatalf("a picked season of an owned show: %v", err)
	}
}

// An open ask whose title is owned on a media server says so on Requests,
// so staff need not approve it.
func TestAskViewsOwnedOn(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.svc.Ask(ctx, r.ana, "900002"); err != nil {
		t.Fatal(err)
	}
	ownOn(t, r, "Debrid Plex", [2]string{"movie", "tmdb:900002"})
	vs, err := r.svc.Views(ctx, "a.tmdb_id = ?", "900002")
	if err != nil || len(vs) != 1 || len(vs[0].OwnedOn) != 1 || vs[0].OwnedOn[0] != "Debrid Plex" {
		t.Fatalf("views %+v %v", vs, err)
	}
}
