package alerts

import (
	"bytes"
	"context"
	"database/sql"
	"log"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

func ntfySend(t *testing.T, answer func(int) (int, string), m Message) ([]appCall, error) {
	t.Helper()
	s, v := open(t)
	base, got := fakeApp(t, answer)
	a, err := Add(context.Background(), s, v, Input{Name: "Phone", Kind: "ntfy", ServerURL: base, Topic: "holyarrs", AllowLocal: &yes}, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	snd := &Sender{Store: s, Vault: v, Backoff: []time.Duration{}, Pictures: "https://meta.example/metadata/v1/img"}
	err = snd.SendOne(context.Background(), a, m)
	return got(), err
}

func TestNtfyAttachesPoster(t *testing.T) {
	calls, err := ntfySend(t, ok200, Message{Moment: MomentReady, Subject: "Ready to watch: Dune (2021)", Text: "Dune is in the Library.",
		Poster: tgPoster, AskedBy: []string{"ana", "ben"}, About: "A duke's son\nleads desert warriors."})
	if err != nil || len(calls) != 1 || calls[0].header.Get("Attach") != tgPoster {
		t.Fatalf("calls %+v %v", calls, err)
	}
	if want := "Dune is in the Library.\nRequested by ana, ben\n\nA duke's son leads desert warriors."; calls[0].body != want {
		t.Fatalf("body %q", calls[0].body)
	}
}

func TestNtfyAttachesOwnPicturesAsJPEG(t *testing.T) {
	calls, err := ntfySend(t, ok200, Message{Moment: MomentImport, Subject: "x", Poster: "https://meta.example/metadata/v1/img/album/abc/500.webp"})
	if err != nil || calls[0].header.Get("Attach") != "https://meta.example/metadata/v1/img/album/abc/500.jpg" {
		t.Fatalf("calls %+v %v", calls, err)
	}
}

// A server or proxy that will not take the picture or the buttons still gets
// the text, and the log says why without the token.
func TestNtfyRefusedExtrasFallBackToText(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, code := range []int{400, 413} {
		for name, m := range map[string]Message{
			"both":    {Poster: tgPoster, Movie: &Movie{TMDB: "438631"}},
			"picture": {Poster: tgPoster},
			"buttons": {Movie: &Movie{TMDB: "438631"}},
		} {
			m.Moment, m.Subject, m.Text = MomentReady, "x", "Dune is ready"
			s, v := open(t)
			base, got := fakeApp(t, func(n int) (int, string) {
				if n == 1 {
					return code, `{"error":"header refused for ` + ntfyToken + `"}`
				}
				return ok200(n)
			})
			a, err := Add(context.Background(), s, v, Input{Name: "Phone", Kind: "ntfy", ServerURL: base, Topic: "holyarrs", AppToken: ntfyToken, AllowLocal: &yes}, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			err = (&Sender{Store: s, Vault: v, Backoff: []time.Duration{}}).SendOne(context.Background(), a, m)
			c := got()
			if err != nil || len(c) != 2 {
				t.Fatalf("%d %s: calls %+v %v", code, name, c, err)
			}
			if h := c[1].header; h.Get("Attach")+h.Get("Actions") != "" || h.Get("Title") != "x" || h.Get("Authorization") == "" || c[1].body != "Dune is ready" {
				t.Errorf("%d %s: second call %+v", code, name, c[1])
			}
		}
	}
	noSecret(t, "the log", logs.String())
	if !strings.Contains(logs.String(), "header refused for") {
		t.Errorf("log %q", logs.String())
	}
}

// A plain message has nothing to leave out, so a refusal is sent once.
func TestNtfyRefusedTextIsNotSentTwice(t *testing.T) {
	calls, err := ntfySend(t, func(int) (int, string) { return 400, `{}` }, Message{Moment: MomentReady, Subject: "x", Text: "Hi"})
	if err == nil || len(calls) != 1 {
		t.Fatalf("calls %+v %v", calls, err)
	}
}

// A message that only names its title gets its picture, description and
// buttons from the Library.
func TestNtfyFillsFromTitle(t *testing.T) {
	s, v := open(t)
	ctx := context.Background()
	base, got := fakeApp(t, ok200)
	if _, err := Add(ctx, s, v, Input{Name: "Phone", Kind: "ntfy", ServerURL: base, Topic: "holyarrs", AllowLocal: &yes}, domain.System); err != nil {
		t.Fatal(err)
	}
	id, _ := showWorld(t, s)
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE titles SET poster_url = ?, overview = 'A duke.', source_ids = json_set(coalesce(source_ids, '{}'), '$.tmdb', '95396', '$.imdb', NULL) WHERE id = ?`, tgPoster, id)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := (&Sender{Store: s, Vault: v, Backoff: []time.Duration{}}).Send(ctx, Message{Moment: MomentWaiting, Subject: "Asked", Text: "ana asked", TitleID: id}); err != nil {
		t.Fatal(err)
	}
	c := got()
	if len(c) != 1 || c[0].header.Get("Attach") != tgPoster || c[0].body != "ana asked\n\nA duke." || c[0].header.Get("Actions") != "view, TMDB, https://www.themoviedb.org/tv/95396" {
		t.Fatalf("calls %+v", c)
	}
}

// A busy ntfy is tried again later, never answered with a second message.
func TestNtfyBusyDoesNotFallBack(t *testing.T) {
	calls, err := ntfySend(t, func(int) (int, string) { return 502, `{}` }, Message{Moment: MomentReady, Subject: "x", Poster: tgPoster})
	if err == nil || !retryable(err) || len(calls) != 1 {
		t.Fatalf("calls %+v %v", calls, err)
	}
}

// A picture only the local network can reach, or none, is left out.
func TestNtfyNoPublicPictureSendsText(t *testing.T) {
	calls, err := ntfySend(t, ok200, Message{Moment: MomentReady, Subject: "x", Text: "Hi", Poster: "http://192.168.1.2/p.jpg"})
	if err != nil || len(calls) != 1 || calls[0].header.Get("Attach") != "" || !strings.HasPrefix(calls[0].body, "Hi") {
		t.Fatalf("calls %+v %v", calls, err)
	}
}

// ntfy counts bytes, not letters, and takes 4096 or more as a file, which a
// server without file storage refuses.
func TestNtfyKeepsItsByteLimit(t *testing.T) {
	for _, letter := range []string{"a", "é", "語", "🎬"} {
		calls, err := ntfySend(t, ok200, Message{Moment: MomentReady, Subject: "x", Text: strings.Repeat(letter, 5000), Poster: tgPoster, AskedBy: []string{"ana"}, About: "A duke."})
		if err != nil || len(calls) != 1 {
			t.Fatalf("%s: calls %d %v", letter, len(calls), err)
		}
		body := calls[0].body
		if len(body) > 4095 || len(body) < 4080 || !utf8.ValidString(body) || !strings.HasSuffix(body, "…") {
			t.Errorf("%s: %d bytes, valid %v", letter, len(body), utf8.ValidString(body))
		}
	}
}

// The title's pages open from buttons, the same ones as under a Telegram
// message.
func TestNtfyLinkButtons(t *testing.T) {
	mbid := "0a1b2c3d-0000-4000-8000-00000000abcd"
	for _, c := range []struct {
		name, want string
		m          Message
	}{
		{"movie", "view, TMDB, https://www.themoviedb.org/movie/438631; view, IMDb, https://www.imdb.com/title/tt1160419/", Message{Movie: &Movie{TMDB: "438631", IMDb: "tt1160419"}}},
		{"show", "view, TMDB, https://www.themoviedb.org/tv/1399", Message{Show: &Show{TMDB: "1399"}}},
		{"album", "view, MusicBrainz, https://musicbrainz.org/release-group/" + mbid, Message{AlbumMBID: mbid}},
		{"artist", "view, MusicBrainz, https://musicbrainz.org/artist/" + mbid, Message{Artist: &Artist{MusicBrainz: mbid}}},
		{"hostile id", "", Message{Movie: &Movie{TMDB: "1; http, x, https://evil.example", IMDb: "tt1\r\nX-Evil: 1"}}},
		{"no title", "", Message{}},
	} {
		c.m.Moment, c.m.Subject, c.m.Text = MomentReady, "x", "Ready"
		calls, err := ntfySend(t, ok200, c.m)
		if err != nil || len(calls) != 1 || calls[0].header.Get("Actions") != c.want {
			t.Errorf("%s: calls %+v %v", c.name, calls, err)
		}
	}
}
