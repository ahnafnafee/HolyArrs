package subtitles

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites"
	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites/fakesite"
)

// An address typed with whitespace around it is stored without it, and a
// blank one takes the kind's default.
func TestSiteURLTrimmedOnSave(t *testing.T) {
	in := SiteInput{Kind: "subdl", URL: "  https://api.subdl.test/api/v1 \n", APIKey: "k"}
	if _, err := in.check(); err != nil || in.URL != "https://api.subdl.test/api/v1" {
		t.Fatalf("url %q, %v", in.URL, err)
	}
	k, _ := sites.KindOf("subdl")
	blank := SiteInput{Kind: "subdl", URL: "   ", APIKey: "k"}
	if _, err := blank.check(); err != nil || blank.URL != k.DefaultURL {
		t.Fatalf("blank url %q, %v", blank.URL, err)
	}
}

// A padded address already stored is trimmed when the client is built.
func TestSiteURLStoredPaddedReadTrimmed(t *testing.T) {
	f := newFix(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, f.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(&fakesite.Addic7ed{User: mkUser, Pass: mkPass})
	defer srv.Close()
	r, err := AddSite(ctx, f.st, v, SiteInput{Kind: "addic7ed", URL: srv.URL, AllowLocalNetwork: true, Username: mkUser, Password: mkPass}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE subtitle_sites SET url = ? WHERE id = ?", " "+srv.URL+" ", r.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	res, err := (&Service{Store: f.st, Vault: v}).TestSite(ctx, r.ID)
	if err != nil || !res.OK {
		t.Fatalf("test result %+v %v", res, err)
	}
}
