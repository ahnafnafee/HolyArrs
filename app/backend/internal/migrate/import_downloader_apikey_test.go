package migrate

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/secrets"
	"github.com/HolyArrs/holyarrs/app/backend/internal/migrate/secretsfile"
)

// A qBittorrent read with its API key (5.2 and later) keeps that key and no
// user name, since a user name makes HolyArrs send the key as a password; the
// next app that knows its user name does not add one.
func TestImportedQbittorrentKeepsAPIKey(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, l.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	l.mv.Secrets = v
	if err := secretsfile.SaveMoveCredential(ctx, l.st, v, string(QBittorrent), secretsfile.MoveCredential{Address: "http://10.0.0.5:8090", APIKey: "qbt-test-key", Username: "typo", Password: "never-tried", AllowLocalNetwork: true}, domain.System); err != nil {
		t.Fatal(err)
	}
	r := &run{m: l.mv, ctx: ctx, by: domain.Actor{Kind: "user", ID: 1}, owner: 1, people: map[string]int64{}, rep: &Report{Counts: map[string]int{}}}
	r.move = newTestMove(t, l)
	it := Item{Key: "downloader:qbit", Name: "qBittorrent", Downloader: &DownloaderPlan{Adapter: "qbittorrent", URL: "http://10.0.0.5:8090", Username: "admin"}}
	if got, why := r.one(GroupDownloaders, it); got != ResCreated || !strings.Contains(why, "keeps the key you typed") {
		t.Fatal(got, why)
	}
	check := func(when string) {
		t.Helper()
		var ref *int64
		var user, state string
		if err := l.st.Read().QueryRow("SELECT secret_ref, username, state FROM downloaders WHERE name = 'qBittorrent'").Scan(&ref, &user, &state); err != nil || ref == nil {
			t.Fatal(when, ref, err)
		}
		if got, _ := v.Get(ctx, *ref); got != "qbt-test-key" || user != "" || state != "disabled" {
			t.Fatalf("%s: user %q state %s, right key %v", when, user, state, got == "qbt-test-key")
		}
	}
	check("import")
	again := it
	again.Key = "downloader:qbit-from-radarr"
	if got, why := r.one(GroupDownloaders, again); got != ResAlready || strings.Contains(why, "user name") {
		t.Fatal(got, why)
	}
	check("second app")
}

// Radarr read first brings its qBittorrent without a password; the password
// typed later to read qBittorrent goes with it, nothing asks for it again,
// it stays paused, and Undo takes only the password out.
func TestImportFillsKeyTypedAfterTheDownloaderCame(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, l.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	l.mv.Secrets = v
	by := domain.Actor{Kind: "user", ID: 1}
	start := func() *run {
		r := &run{m: l.mv, ctx: ctx, by: by, owner: 1, people: map[string]int64{}, rep: &Report{Counts: map[string]int{}}}
		r.move = newTestMove(t, l)
		return r
	}
	it := Item{Key: "downloader:http://10.0.0.5:8090", Name: "qBittorrent", Needs: "your password", Downloader: &DownloaderPlan{Adapter: "qbittorrent", URL: "http://10.0.0.5:8090", Username: "radarr"}}
	r := start()
	if got, why := r.one(GroupDownloaders, it); got != ResCreated || r.needsAfter(it, got) != "your password" {
		t.Fatal(got, why, r.needsAfter(it, got))
	}
	// Imported again with still no password: it still asks for it.
	if got, why := start().one(GroupDownloaders, it); got != ResAlready || r.needsAfter(it, got) != "your password" {
		t.Fatal(got, why, r.needsAfter(it, got))
	}
	if err := secretsfile.SaveMoveCredential(ctx, l.st, v, string(QBittorrent), secretsfile.MoveCredential{Address: "http://10.0.0.5:8090", Username: "admin", Password: "typed-pass", AllowLocalNetwork: true}, by); err != nil {
		t.Fatal(err)
	}
	// Pointed at another host (or scheme) since: that one never gets the password.
	move := func(url string) {
		t.Helper()
		if err := l.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloaders SET url = ?", url)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, other := range []string{"http://10.0.0.99:8090", "https://10.0.0.5:8090", "http://10.0.0.5:9999"} {
		move(other)
		o := start()
		o.dry = true
		if got, _ := o.one(GroupDownloaders, it); strings.HasPrefix(other, "https") && o.needsAfter(it, got) != "your password" {
			t.Fatal("the preview says no password is needed")
		}
		plan := &Plan{Groups: []Group{{Name: GroupDownloaders, Items: []Item{it}}}}
		l.mv.markKeptKeys(ctx, plan)
		if strings.HasPrefix(other, "https") && plan.Groups[0].Items[0].Needs != "your password" {
			t.Fatal("Choose says no password is needed")
		}
		o.dry = false
		got, why := o.one(GroupDownloaders, it)
		if strings.HasPrefix(other, "https") && o.needsAfter(it, got) != "your password" {
			t.Fatal("nothing filled and nothing asked for", why)
		}
		if strings.Contains(why, "keeps") || l.count(t, "SELECT count(*) FROM downloaders WHERE secret_ref IS NOT NULL") != 0 {
			t.Fatal(other, why)
		}
	}
	move("http://10.0.0.5:8090")
	// As an app that reached it outside the home network left it.
	if err := l.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloaders SET allow_local_network = 0")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r = start()
	r.dry = true
	if got, why := r.one(GroupDownloaders, it); got != ResAlready || !strings.Contains(why, "will keep the password") || r.needsOf(it) != "" {
		t.Fatal(got, why, r.needsOf(it))
	}
	r.dry = false
	if got, why := r.one(GroupDownloaders, it); got != ResAlready || !strings.Contains(why, "now keeps the password you typed to read it and may reach the local network") {
		t.Fatal(got, why)
	}
	row := func() domain.Downloader {
		t.Helper()
		ds, err := database.Select[domain.Downloader](ctx, l.st.Read(), "downloaders", "url = 'http://10.0.0.5:8090'")
		if err != nil || len(ds) != 1 {
			t.Fatal(len(ds), err)
		}
		return ds[0]
	}
	d := row()
	if d.SecretRef == nil || !d.AllowLocal || d.Username != "admin" || d.State != "disabled" {
		t.Fatalf("key %v user %q state %s", d.SecretRef != nil, d.Username, d.State)
	}
	if got, _ := v.Get(ctx, *d.SecretRef); got != "typed-pass" {
		t.Fatal("another password")
	}
	// A repeat adds nothing.
	if _, why := r.one(GroupDownloaders, it); strings.Contains(why, "keeps") {
		t.Fatal(why)
	}
	mark := func() madeRow {
		t.Helper()
		var x madeRow
		if err := l.st.Read().QueryRow("SELECT key, what, before, after, fingerprint, row_id, move_id FROM move_made WHERE what = 'downloader_key'").
			Scan(&x.key, &x.what, &x.before, &x.after, &x.fp, &x.row, &x.move); err != nil {
			t.Fatal(err)
		}
		return x
	}
	// Resumed since: it stays as it is.
	set := func(state string) {
		t.Helper()
		if err := l.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloaders SET state = ? WHERE id = ?", state, d.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	set("ok")
	if res, why := l.mv.undoOne(ctx, mark(), by); res != ResKept || row().SecretRef == nil {
		t.Fatal(res, why)
	}
	set("disabled")
	// So does one whose user name the owner changed.
	user := func(name string) {
		t.Helper()
		if err := l.st.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE downloaders SET username = ? WHERE id = ?", name, d.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	user("mine")
	if res, why := l.mv.undoOne(ctx, mark(), by); res != ResKept || row().Username != "mine" {
		t.Fatal(res, why)
	}
	user("admin")
	if res, why := l.mv.undoOne(ctx, mark(), by); res != ResRemoved {
		t.Fatal(res, why)
	}
	if d := row(); d.SecretRef != nil || d.AllowLocal || d.Username != "radarr" {
		t.Fatalf("after undo: key %v user %q", d.SecretRef != nil, d.Username)
	}
}

// A plan asks for no key that is kept, and still asks for one that is not.
func TestPlanAsksOnlyForKeysNotKept(t *testing.T) {
	l := newMoveLab(t)
	ctx := context.Background()
	v, err := secrets.Open(ctx, l.st, make([]byte, secrets.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	l.mv.Secrets = v
	if err := secretsfile.SaveMoveCredential(ctx, l.st, v, string(SABnzbd), secretsfile.MoveCredential{Address: "http://10.0.0.6:8080", APIKey: "sab-test-key"}, domain.System); err != nil {
		t.Fatal(err)
	}
	item := func(url string) Item {
		return Item{Key: "downloader:" + url, Needs: "your key", Detail: "added paused until you type your key", Downloader: &DownloaderPlan{Adapter: "sabnzbd", URL: url}}
	}
	p := &Plan{Groups: []Group{{Name: GroupDownloaders, Items: []Item{item("http://10.0.0.6:8080"), item("http://10.0.0.7:8080")}}}}
	l.mv.markKeptKeys(ctx, p)
	kept, asked := p.Groups[0].Items[0], p.Groups[0].Items[1]
	if kept.Needs != "" || strings.Contains(kept.Detail, "type") || asked.Needs != "your key" || !strings.Contains(asked.Detail, "type your key") {
		t.Fatalf("kept %q %q, asked %q %q", kept.Needs, kept.Detail, asked.Needs, asked.Detail)
	}
}
