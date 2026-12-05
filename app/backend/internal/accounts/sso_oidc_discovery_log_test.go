package accounts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

func TestLogOIDCDiscoveryFailureNamesCause(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	now := time.Now()
	oidcDiscoveryLog.last = time.Time{}
	logOIDCDiscoveryFailure(now, fmt.Errorf("dial: %w", outbound.ErrAddressRefused))
	if !strings.Contains(buf.String(), "HOLYARRS_OIDC_ALLOW_LOCAL_NETWORK") {
		t.Fatalf("private-address hint missing: %q", buf.String())
	}
	buf.Reset()
	logOIDCDiscoveryFailure(now.Add(time.Second), errors.New("boom"))
	if buf.Len() != 0 {
		t.Fatalf("second line inside a minute: %q", buf.String())
	}
	logOIDCDiscoveryFailure(now.Add(2*time.Minute), errors.New("boom"))
	if !strings.Contains(buf.String(), "could not reach the provider: boom") {
		t.Fatalf("generic cause missing: %q", buf.String())
	}
}

func TestOIDCPrivateProviderLogsHint(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	oidcDiscoveryLog.last = time.Time{}
	r, err := newOIDCRuntime(OIDCOptions{Issuer: "https://127.0.0.1:9/realms/x", ClientID: "c",
		RedirectURL: "https://holy.example/api/v1/auth/oidc/callback"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.cancel()
	if err := r.ensureProvider(context.Background()); err == nil {
		t.Fatal("private address must be refused")
	}
	if !r.refusedLocalAddress() {
		t.Fatal("settings Test must learn the address was refused")
	}
	if !strings.Contains(buf.String(), "HOLYARRS_OIDC_ALLOW_LOCAL_NETWORK") {
		t.Fatalf("hint missing from log: %q", buf.String())
	}
}

func TestLogOIDCDiscoveryFailureEdges(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	oidcDiscoveryLog.last = time.Time{}
	now := time.Now()
	logOIDCDiscoveryFailure(now, fmt.Errorf("x: %w", errOIDCSuppressed))
	if buf.Len() != 0 || !oidcDiscoveryLog.last.IsZero() {
		t.Fatalf("held-back retry logged or used the slot: %q", buf.String())
	}
	logOIDCDiscoveryFailure(now, fmt.Errorf("dial: %w", outbound.ErrMetadataRefused))
	if strings.Contains(buf.String(), "ALLOW_LOCAL_NETWORK") || !strings.Contains(buf.String(), "metadata") {
		t.Fatalf("metadata address must not suggest the local-network setting: %q", buf.String())
	}
}
