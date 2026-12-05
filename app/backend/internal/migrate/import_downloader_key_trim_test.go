package migrate

import (
	"context"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/migrate/secretsfile"
)

// A SABnzbd key kept with whitespace around it is carried without it.
func TestImportedDownloaderKeyTrimmed(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, l.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	l.mv.Secrets = v
	if err := secretsfile.SaveMoveCredential(ctx, l.st, v, string(SABnzbd), secretsfile.MoveCredential{Address: "http://192.168.1.20:8585/", APIKey: " sab-test-key\n", AllowLocalNetwork: true}, domain.System); err != nil {
		t.Fatal(err)
	}
	r := &run{m: l.mv, ctx: ctx, by: domain.Actor{Kind: "user", ID: 1}, owner: 1, people: map[string]int64{}, rep: &Report{Counts: map[string]int{}}}
	r.move = newTestMove(t, l)
	it := Item{Key: "downloader:sab", Name: "SABnzbd", Downloader: &DownloaderPlan{Adapter: "sabnzbd", URL: "http://192.168.1.20:8585"}}
	if got, why := r.one(GroupDownloaders, it); got != ResCreated {
		t.Fatal(got, why)
	}
	var ref *int64
	if err := l.st.Read().QueryRow("SELECT secret_ref FROM downloaders WHERE name = 'SABnzbd'").Scan(&ref); err != nil || ref == nil {
		t.Fatal(ref, err)
	}
	if got, _ := v.Get(ctx, *ref); got != "sab-test-key" {
		t.Fatalf("carried key %q", got)
	}
}
