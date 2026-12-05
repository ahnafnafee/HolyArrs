package downloads

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

const privateTorrent = "d4:infod6:lengthi1e4:name1:a12:piece lengthi1e6:pieces20:xxxxxxxxxxxxxxxxxxxx7:privatei1eee"

func linkSrv(t *testing.T) (domain.Source, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			_, _ = w.Write(grabPayload)
		case "/private":
			_, _ = w.Write([]byte(privateTorrent))
		case "/magnet":
			http.Redirect(w, r, "magnet:?xt=urn:btih:29be7bfa8759643f2d5dac9f94d516c3378696ed&dn=x", http.StatusFound)
		case "/junk":
			_, _ = w.Write([]byte("<html>"))
		}
	}))
	t.Cleanup(srv.Close)
	return domain.Source{URL: srv.URL + "/api", AllowLocal: true}, srv.URL
}

func TestSeederCheckLinkHash(t *testing.T) {
	src, base := linkSrv(t)
	want, err := torrentFileHash(grabPayload)
	if err != nil {
		t.Fatal(err)
	}
	if h, priv, err := LinkHash(context.Background(), base+"/file", src); err != nil || h != want || priv {
		t.Fatalf("file: %q %v %v", h, priv, err)
	}
	if h, priv, err := LinkHash(context.Background(), base+"/magnet", src); err != nil || h != "29be7bfa8759643f2d5dac9f94d516c3378696ed" || priv {
		t.Fatalf("magnet: %q %v %v", h, priv, err)
	}
	if _, priv, err := LinkHash(context.Background(), base+"/private", src); err != nil || !priv {
		t.Fatalf("private: %v %v", priv, err)
	}
	if _, _, err := LinkHash(context.Background(), base+"/junk", src); err == nil {
		t.Fatal("junk read as a torrent")
	}
}

func TestSeederCheckLinkHash_LocalAddressNeedsTheSourceToAllowIt(t *testing.T) {
	src, base := linkSrv(t)
	src.AllowLocal = false
	if _, _, err := LinkHash(context.Background(), base+"/file", src); err == nil {
		t.Fatal("reached a local address the Source may not use")
	}
}
