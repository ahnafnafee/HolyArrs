package downloads

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// sabGrab sends a usenet Release whose public link answers with body to a
// SABnzbd that only HolyArrs can upload to (the Source has no local access).
func sabGrab(t *testing.T, body string) (*fakeSab, error) {
	t.Helper()
	publicFileServer(t, []byte(body))
	w, m := grabWorld(t, "http://public.example/getnzb?id=1&apikey=k", nil)
	ctx := context.Background()
	f := &fakeSab{}
	u := startSab(t, f)
	m.FromVault = func(context.Context, int64) (string, error) { return sabKey, nil }
	var ref int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO secrets (kind, value, created_at, created_by, updated_at, updated_by) VALUES ('downloader_key', 'sealed', '', '{}', '', '{}')`)
		if err != nil {
			return err
		}
		ref, _ = res.LastInsertId()
		_, err = tx.Exec("UPDATE releases SET protocol = 'usenet' WHERE id = ?", w.relID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	w.addDownloader(t, &domain.Downloader{Name: "Lab SABnzbd", Adapter: "sabnzbd", Protocol: "usenet", URL: u, Category: "movies", Priority: 1, AllowLocal: true, SecretRef: &ref})
	_, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	return f, err
}

func TestGrabSabnzbdPageInsteadOfNZBIsNotSentAndTriedAgain(t *testing.T) {
	f, err := sabGrab(t, "<!DOCTYPE html>\n<html><body>Daily download limit reached</body></html>")
	var fe interface{ Final() bool }
	if err == nil || (errors.As(err, &fe) && fe.Final()) {
		t.Fatalf("err = %v, want a retryable error", err)
	}
	if len(f.added) != 0 {
		t.Fatalf("SABnzbd got %+v", f.added)
	}
}

// The fake SABnzbd has no addfile, so reaching it proves the file passed the
// check and was uploaded: a real NZB in Latin-1, and one with a bad character
// that SABnzbd itself gets to judge.
func TestGrabSabnzbdUploadsARealNZB(t *testing.T) {
	for _, body := range []string{
		`<?xml version="1.0" encoding="iso-8859-1"?><nzb><file poster="Jos` + "\xe9" + `"></file></nzb>`,
		"<?xml version=\"1.0\"?>\n<nzb>\n<file subject=\"a & b\"></file></nzb>",
	} {
		f, err := sabGrab(t, body)
		if err == nil || !strings.Contains(err.Error(), "sabnzbd addfile") || len(f.added) != 0 {
			t.Fatalf("err = %v, want the upload to be tried", err)
		}
	}
}
