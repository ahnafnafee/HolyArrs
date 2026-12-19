package metadata

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAddressesFromReadsCloudflaresTrace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/trace" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("fl=1\nh=api.holyarrs.com\nip=198.51.100.4\nts=1\n"))
	}))
	defer srv.Close()
	got, err := addressesFrom(context.Background(), srv.URL, func(net.IP) bool { return true })
	if err != nil || !slices.Equal(got, []string{"198.51.100.4"}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestAddressesFromAsksWithoutACredential(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metadata/v1/ip" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"ip":"::ffff:203.0.113.9"}`))
	}))
	defer srv.Close()
	got, err := addressesFrom(context.Background(), srv.URL, func(net.IP) bool { return true })
	if err != nil || !slices.Equal(got, []string{"203.0.113.9"}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestOwnAddressesOnlyWithTheHolyArrsServer(t *testing.T) {
	h := &Hosted{Modes: NewModes(func(k string) string {
		if k == EnvMode {
			return "off"
		}
		return ""
	})}
	if _, err := h.OwnAddresses(context.Background()); !errors.Is(err, ErrSourceOff) {
		t.Fatalf("got %v", err)
	}
}

func TestAddressesFromRefusesAnAnswerThatIsNoAddress(t *testing.T) {
	for _, body := range []string{`{"ip":"<script>"}`, `not json`, `{"ip":"` + strings.Repeat("1", 5000) + `"}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		if got, err := addressesFrom(context.Background(), srv.URL, func(net.IP) bool { return true }); err == nil || got != nil {
			t.Fatalf("%q: %v %v", body, got, err)
		}
		srv.Close()
	}
}
