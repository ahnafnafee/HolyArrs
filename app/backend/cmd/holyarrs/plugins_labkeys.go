//go:build labkeys

package main

import (
	"crypto/tls"
	"crypto/x509"
	"log"
	"net/http"
	"os"
	"strings"
)

// labPluginKeys adds one extra trusted plugin-list key from
// HOLYARRS_LAB_PLUGIN_KEY (base64 ed25519). Only lab builds made with
// -tags labkeys contain this; normal and release builds use the stub.
func labPluginKeys() []string {
	if k := strings.TrimSpace(os.Getenv("HOLYARRS_LAB_PLUGIN_KEY")); k != "" {
		return []string{k}
	}
	return nil
}

// labTransport also trusts the certificate in HOLYARRS_LAB_PLUGIN_CA (a PEM
// file), so a lab can serve signed lists from its own https server. Only
// lab builds made with -tags labkeys contain this.
func labTransport() http.RoundTripper {
	p := strings.TrimSpace(os.Getenv("HOLYARRS_LAB_PLUGIN_CA"))
	if p == "" {
		return nil
	}
	pem, err := os.ReadFile(p)
	pool, perr := x509.SystemCertPool()
	if perr != nil {
		pool = x509.NewCertPool()
	}
	if err != nil || !pool.AppendCertsFromPEM(pem) {
		log.Printf("plugins: lab certificate %s not read; skipped", p)
		return nil
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return t
}
