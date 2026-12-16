package mediafiles_test

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestServerCopyGoodEnoughAndCurrent(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rules, err := mediafiles.DefaultRules(context.Background(), s.Read(), "movie")
	if err != nil {
		t.Fatal(err)
	}
	copyOf := func(name, res string) mediafiles.ServerCopy {
		return mediafiles.ServerCopy{Name: name, MediaInfo: map[string]any{"resolution": res, "video_codec": "h264"}}
	}
	if copyOf("Arrival (2016)", "480p").GoodEnough(mediafiles.Title{}, rules) {
		t.Error("480p counts as good enough")
	}
	// No source in the name: 1080p gets the benefit of the doubt.
	if !copyOf("Arrival (2016)", "1080p").GoodEnough(mediafiles.Title{}, rules) {
		t.Error("an unnamed 1080p copy does not count as good enough")
	}
	if cur := copyOf("Arrival.2016.720p.HDTV", "720p").Current(mediafiles.Title{}, rules); cur == nil || cur.Step == "" {
		t.Errorf("no current: %+v", cur)
	}
}

// Only a release better than the server's copy counts as a gain, also when
// the copy is sharper than every step the rules list.
func TestServerCopyOnlyBetterGains(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	rules, err := mediafiles.DefaultRules(context.Background(), s.Read(), "movie")
	if err != nil {
		t.Fatal(err)
	}
	gains := func(rules mediafiles.PickRulesBody, c mediafiles.ServerCopy, name string) bool {
		cur := c.Current(mediafiles.Title{}, rules)
		if cur == nil {
			t.Fatalf("no current for %q", c.Name)
		}
		return mediafiles.Gains(mediafiles.ReleaseFacts{Name: name, Parse: releasename.Parse(name, releasename.Hints{})}, rules, cur)
	}
	hdtv := mediafiles.ServerCopy{Name: "Film.2020.720p.HDTV.x264-GRP", MediaInfo: map[string]any{"resolution": "720p"}}
	if gains(rules, hdtv, "Film.2020.720p.HDTV.x264-OTHER") {
		t.Error("the same quality counts as better")
	}
	if !gains(rules, hdtv, "Film.2020.1080p.WEB-DL.DDP5.1.H.264-GRP") {
		t.Error("1080p WEB does not beat 720p HDTV")
	}
	// Rules without any 4K step: a 4K copy is not beaten by 1080p.
	var no4k mediafiles.PickRulesBody = rules
	no4k.Steps = nil
	for _, st := range rules.Steps {
		if !strings.HasPrefix(st.Quality, "2160p") {
			no4k.Steps = append(no4k.Steps, st)
		}
	}
	uhd := mediafiles.ServerCopy{Name: "Film (2020)", MediaInfo: map[string]any{"resolution": "2160p", "hdr": "HDR10"}}
	if !uhd.GoodEnough(mediafiles.Title{}, no4k) {
		t.Error("a 4K copy is below rules that stop at 1080p")
	}
	if gains(no4k, uhd, "Film.2020.1080p.WEB-DL.DDP5.1.H.264-GRP") {
		t.Error("1080p WEB beats a 4K copy")
	}
}
