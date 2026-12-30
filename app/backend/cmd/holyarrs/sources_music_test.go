package main

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
)

// The MusicBrainz client switches to the local one only when the music
// settings allow the local network, or a mirror is set by env.
func TestMusicSourceClientFollowsAllowLocal(t *testing.T) {
	t.Setenv("HOLYARRS_MUSICBRAINZ_URL", "")
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	d := library.DefaultMusic()
	d.AllowLocal = false
	if err := library.SetMusicDefaults(ctx, s, d, domain.System); err != nil {
		t.Fatal(err)
	}
	m := musicSource(s, "t")
	pub := m.Client(ctx)
	if m.Client(ctx) != pub {
		t.Fatal("client changed with no setting change")
	}
	d.AllowLocal = true
	if err := library.SetMusicDefaults(ctx, s, d, domain.System); err != nil {
		t.Fatal(err)
	}
	if m.Client(ctx) == pub {
		t.Fatal("AllowLocal did not switch the client")
	}
	if got := m.BaseURL(ctx); got != d.MusicBrainzURL {
		t.Fatalf("base url %q, want %q", got, d.MusicBrainzURL)
	}
	t.Setenv("HOLYARRS_MUSICBRAINZ_URL", "http://mirror.lan:5000")
	e := musicSource(s, "t")
	if got := e.BaseURL(ctx); got != "http://mirror.lan:5000" {
		t.Fatalf("env base url %q", got)
	}
}

// HOLYARRS_MUSICBRAINZ_INTERVAL only changes the spacing for a custom
// MusicBrainz URL, and only a positive duration; the default limiter stays
// in place otherwise.
func TestMusicSourceLimiterInterval(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cases := []struct {
		name      string
		url       string
		interval  string
		wantEvery time.Duration
	}{
		{"custom URL unset ignores interval", "", "100ms", 0},
		{"musicbrainz.org itself keeps default", "https://musicbrainz.org", "100ms", 0},
		{"custom URL applies interval", "http://mirror.lan:5000", "100ms", 100 * time.Millisecond},
		{"empty interval keeps default", "http://mirror.lan:5000", "", 0},
		{"invalid interval keeps default", "http://mirror.lan:5000", "slow", 0},
		{"zero interval keeps default", "http://mirror.lan:5000", "0s", 0},
		{"negative interval keeps default", "http://mirror.lan:5000", "-100ms", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOLYARRS_MUSICBRAINZ_URL", c.url)
			t.Setenv("HOLYARRS_MUSICBRAINZ_INTERVAL", c.interval)
			m := musicSource(s, "t")
			if c.wantEvery == 0 {
				if m.Limiter != nil {
					t.Fatalf("limiter %+v, want default", m.Limiter)
				}
				return
			}
			if m.Limiter == nil {
				t.Fatal("limiter is nil, want custom interval")
			}
			if m.Limiter.Every != c.wantEvery {
				t.Fatalf("Every = %s, want %s", m.Limiter.Every, c.wantEvery)
			}
			if m.Limiter.MemberEvery != 0 {
				t.Fatalf("MemberEvery = %s, want default", m.Limiter.MemberEvery)
			}
		})
	}
}

// The public MusicBrainz keeps its one request a second whatever is set,
// and a pause that is not used always says why.
func TestMusicBrainzPause(t *testing.T) {
	own := "http://mirror.lan:5000"
	for _, c := range []struct {
		address, interval string
		want              time.Duration
		says              bool
	}{
		{own, "100ms", 100 * time.Millisecond, false},
		{" " + own + "/ ", " 2s ", 2 * time.Second, false},
		{"http://10.0.0.5:5000", "1ms", time.Millisecond, false},
		{"https://notmusicbrainz.org", "10ms", 10 * time.Millisecond, false},
		{"https://musicbrainz.org.example.com", "10ms", 10 * time.Millisecond, false},
		{own, "", 0, false},
		{"", "", 0, false},
		{"https://musicbrainz.org", "", 0, false},
		{"", "10ms", 0, true},
		{" ", "10ms", 0, true},
		{"https://musicbrainz.org", "10ms", 0, true},
		{" https://musicbrainz.org/", "10ms", 0, true},
		{"https://musicbrainz.org:443/", "10ms", 0, true},
		{"https://a:b@MusicBrainz.org./", "10ms", 0, true},
		{"https://beta.musicbrainz.org", "10ms", 0, true},
		{"musicbrainz.org", "10ms", 0, true},
		{own, "100", 0, true},
		{own, "0.1", 0, true},
		{own, "0", 0, true},
		{own, "-1s", 0, true},
		{own, "slow", 0, true},
	} {
		got, ignored := musicBrainzPause(c.address, c.interval)
		if got != c.want || (ignored != "") != c.says {
			t.Errorf("address %q, interval %q: pause %s, says %q; want %s, says something %v", c.address, c.interval, got, ignored, c.want, c.says)
		}
	}
}
