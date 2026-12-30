package alerts

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// relay is a mail server that, like Google's, hangs up on a client that
// calls itself localhost. It keeps the greetings it was given.
type relay struct {
	port       int
	cert       *tls.Certificate // for STARTTLS, and from the start with tlsFirst
	tlsFirst   bool
	refuseEHLO bool // an old server that only knows HELO
	refuseAll  bool // takes no greeting at all

	mu     sync.Mutex
	hellos []string
	mails  int
}

func (r *relay) start(t *testing.T) *relay {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	r.port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go r.serve(c)
		}
	}()
	return r
}

func (r *relay) serve(c net.Conn) {
	defer c.Close()
	secure := func() { c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{*r.cert}}) }
	if r.tlsFirst {
		secure()
	}
	in := bufio.NewReader(c)
	say := func(s string) { _, _ = io.WriteString(c, s+"\r\n") }
	say("220 relay ready")
	data := false
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		verb, arg, _ := strings.Cut(line, " ")
		switch {
		case data:
			if line == "." {
				data = false
				r.mu.Lock()
				r.mails++
				r.mu.Unlock()
				say("250 queued")
			}
		case verb == "EHLO" || verb == "HELO":
			r.mu.Lock()
			r.hellos = append(r.hellos, line)
			r.mu.Unlock()
			switch {
			case arg == "localhost":
				return
			case r.refuseAll, r.refuseEHLO && verb == "EHLO":
				say("550 not today")
			default:
				say("250-relay\r\n250 AUTH PLAIN")
			}
		case verb == "STARTTLS":
			say("220 go on")
			secure()
			in = bufio.NewReader(c)
		case verb == "AUTH":
			say("235 welcome")
		case verb == "DATA":
			data = true
			say("354 go on")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

// got is the greetings so far, joined by |, and how many mails came in.
func (r *relay) got() (string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.hellos, "|"), r.mails
}

func (r *relay) alert(from, security, user string) domain.Alert {
	return domain.Alert{ID: int64(800000 + r.port), Kind: "email", SMTPHost: "127.0.0.1", SMTPPort: r.port, SMTPSecurity: security,
		SMTPFrom: from, SMTPUser: user, StaffTo: "staff@example.test", AllowLocal: true}
}

func TestEmailGreetsWithTheFromDomain(t *testing.T) {
	s, v := open(t)
	for _, tc := range []struct {
		name, from, user string
		refuseEHLO       bool
		want             string
	}{
		{"own domain", "holyarrs@example.test", "", false, "EHLO example.test"},
		{"with a sign-in", "holyarrs@example.test", "luis", false, "EHLO example.test"},
		{"subdomain in capitals", "HolyArrs@Mail.Example.TEST", "", false, "EHLO mail.example.test"},
		{"accented domain", "holyarrs@bücher.example", "", false, "EHLO xn--bcher-kva.example"},
		{"address literal", "holyarrs@[192.168.1.20]", "", false, "EHLO [192.168.1.20]"},
		{"old server with HELO only", "holyarrs@example.test", "", true, "EHLO example.test|HELO example.test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := (&relay{refuseEHLO: tc.refuseEHLO}).start(t)
			snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{}}
			if err := snd.TestOne(context.Background(), r.alert(tc.from, "none", tc.user), Message{Moment: MomentTest, Subject: "Test", Text: "Hello"}); err != nil {
				t.Fatal(err)
			}
			if hellos, mails := r.got(); hellos != tc.want || mails != 1 {
				t.Fatalf("greeting %q, want %q; %d mails", hellos, tc.want, mails)
			}
		})
	}
}

// A server that refuses the name gets one try, as before, and the message
// says what it refused.
func TestEmailRefusedGreetingIsNotRetried(t *testing.T) {
	s, v := open(t)
	r := (&relay{refuseAll: true}).start(t)
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{time.Millisecond, time.Millisecond}}
	err := snd.SendOne(context.Background(), r.alert("holyarrs@example.test", "none", ""), Message{Moment: MomentTest, Subject: "Test", Text: "Hello"})
	if err == nil || err.Error() != "mail server refused the greeting" {
		t.Fatalf("error %v", err)
	}
	if hellos, _ := r.got(); hellos != "EHLO example.test|HELO example.test" {
		t.Fatalf("greetings %q", hellos)
	}
}

// A From address with no usable domain keeps the name Go would have sent.
func TestHelloNameFallsBack(t *testing.T) {
	for from, want := range map[string]string{
		"holyarrs@localhost":      "localhost",
		"holyarrs@nas":            "nas",
		"holyarrs@my_nas.lan":     "localhost",
		`"odd@name"@example.test`: "example.test",
		"holyarrs@":               "localhost",
	} {
		if got := helloName(from); got != want {
			t.Errorf("helloName(%q) = %q, want %q", from, got, want)
		}
	}
}
