package alerts

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The name is the same before and after STARTTLS, and over TLS from the
// start. Go reads the trusted certificates once per process, so the sending
// half runs in a process of its own that trusts the test server's.
func TestEmailGreetsTheSameOverTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	if os.Getenv("SSL_CERT_FILE") == "" || os.Getenv("HOLYARRS_TEST_EMAIL_TLS") == "" {
		ca := filepath.Join(t.TempDir(), "ca.pem")
		if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestEmailGreetsTheSameOverTLS$", "-test.v")
		cmd.Env = append(os.Environ(), "SSL_CERT_FILE="+ca, "HOLYARRS_TEST_EMAIL_TLS=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	s, v := open(t)
	for security, want := range map[string]string{
		"starttls": "EHLO example.test|EHLO example.test",
		"tls":      "EHLO example.test",
	} {
		t.Run(security, func(t *testing.T) {
			r := (&relay{cert: &srv.TLS.Certificates[0], tlsFirst: security == "tls"}).start(t)
			snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{}}
			if err := snd.TestOne(context.Background(), r.alert("holyarrs@example.test", security, "luis"), Message{Moment: MomentTest, Subject: "Test", Text: "Hello"}); err != nil {
				t.Fatal(err)
			}
			if hellos, mails := r.got(); hellos != want || mails != 1 {
				t.Fatalf("greetings %q, want %q; %d mails", hellos, want, mails)
			}
		})
	}
}
