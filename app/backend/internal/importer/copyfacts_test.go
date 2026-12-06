package importer

import (
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

func TestCopyRequirementsNeverUseLanguageLabelsAsAudioProof(t *testing.T) {
	v := mediafiles.Version{Edition: "Director's Cut", AudioLanguages: []string{"en", "fr"}}
	name := "Harbor.of.Glass.2018.Directors.Cut.1080p.BluRay.ENGLISH.FRENCH"
	facts := map[string]any{"inspection_status": "complete", "audio_languages": []string{"en"}}
	if why := copyRefusal(v, name, name, "", facts); why == "" {
		t.Fatal("release label supplied uninspected French audio")
	}
	facts["audio_languages"] = []string{"en", "fr", "ja"}
	if why := copyRefusal(v, name, name, "", facts); why != "" {
		t.Fatal(why)
	}
	if why := copyRefusal(v, "Harbor.of.Glass.2018.Theatrical.1080p.BluRay", "", "", facts); why == "" {
		t.Fatal("theatrical replaced director's cut")
	}
	if why := copyRefusal(v, "Harbor.of.Glass.2018.1080p.BluRay", "", "", facts); why == "" {
		t.Fatal("unknown edition guessed")
	}
	if why := copyRefusal(v, "Harbor.of.Glass.2018.1080p.BluRay", "", "Director's Cut", facts); why != "" {
		t.Fatal(why)
	}
	if facts["edition_source"] != "confirmed" {
		t.Fatal("manual choice was not recorded")
	}
	if why := copyRefusal(mediafiles.Version{}, "unknown", "", "", map[string]any{}); why != "" {
		t.Fatal("old quality-only Version changed:", why)
	}
}

func TestMultipleEditionLabelsRequireExplicitConfirmation(t *testing.T) {
	v := mediafiles.Version{Edition: "Directors Cut Extended"}
	facts := map[string]any{}
	name := "Harbor.of.Glass.2018.Directors.Cut.Extended.1080p.BluRay"
	if why := copyRefusal(v, name, name, "", facts); !strings.Contains(why, "ambiguous") {
		t.Fatalf("multiple edition labels were accepted automatically: %q", why)
	}
	if why := copyRefusal(v, name, name, "Directors Cut Extended", facts); why != "" {
		t.Fatalf("explicit edition confirmation was refused: %s", why)
	}
	if facts["edition_source"] != "confirmed" {
		t.Fatalf("edition source = %v", facts["edition_source"])
	}
}

func TestMultipleEditionLabelsDoNotConstrainLegacyVersion(t *testing.T) {
	facts := map[string]any{}
	name := "Harbor.of.Glass.2018.Directors.Cut.Extended.1080p.BluRay"
	if why := copyRefusal(mediafiles.Version{}, name, name, "", facts); why != "" {
		t.Fatalf("unconstrained Version refused ambiguous labels: %s", why)
	}
	if edition := facts["edition"]; edition != "" {
		t.Fatalf("ambiguous labels were guessed as edition %q", edition)
	}
	if source := facts["edition_source"]; source != "unknown" {
		t.Fatalf("edition source = %v, want unknown", source)
	}
}

// A Radarr pattern places the edition itself; it stays there. Without one in
// the pattern, the edition goes at the end once.
func TestEditionStaysWherePatternPutIt(t *testing.T) {
	placed := "Heat (1995) [tmdbid-949] {edition-Director's Cut} [Bluray-1080p]-GRP.MKV"
	if got := EditionFileName(placed, "Director's Cut"); got != "Heat (1995) [tmdbid-949] {edition-Director's Cut} [Bluray-1080p]-GRP.mkv" {
		t.Errorf("placed by the pattern: %q", got)
	}
	if got := EditionFileName("Heat (1995) 1080p BluRay {edition-Theatrical}.mkv", "Director's Cut"); got != "Heat (1995) 1080p BluRay {edition-Director's Cut}.mkv" {
		t.Errorf("another edition: %q", got)
	}
	if got := EditionFileName("Heat (1995) 1080p BluRay.mkv", "Director's Cut"); got != "Heat (1995) 1080p BluRay {edition-Director's Cut}.mkv" {
		t.Errorf("no edition in the pattern: %q", got)
	}
}

// The pattern's own edition word, in any form, places the edition: nothing is
// added. Without it the edition goes at the end once, cleaned like the name.
func TestNameWithEditionFollowsThePattern(t *testing.T) {
	for _, c := range []struct{ pattern, edition, want string }{
		{"{Movie CleanTitle} {(Release Year)} [tmdbid-{TmdbId}] {edition-{Edition Tags}} {[Quality Full]}", "Director's Cut: Remastered",
			"Heat (1995) [tmdbid-949] {edition-Director's Cut - Remastered} [Bluray-1080p].mkv"},
		{"{Movie Title} ({Release Year}) {Edition Tags} {Quality Full}", "Criterion", "Heat (1995) Criterion Bluray-1080p.mkv"},
		{"{Movie Title} ({Release Year}) {Quality Full}", "IMAX/Extended", "Heat (1995) Bluray-1080p {edition-IMAX-Extended}.mkv"},
	} {
		ns := mediafiles.NamingDefaults()
		ns.FilePattern = c.pattern
		f := mediafiles.NameFacts{Title: "Heat", Year: 1995, Step: "1080p_bluray", Edition: c.edition, TMDB: "949", Ext: ".mkv"}
		if got := NameWithEdition(ns, mediafiles.FileName(ns, f), c.edition); got != c.want {
			t.Errorf("%s: got %q, want %q", c.pattern, got, c.want)
		}
	}
	if got := EditionFileName("Heat (1995) {edition-Theatrical} [WEB].mkv", "Director's Cut"); got != "Heat (1995) [WEB] {edition-Director's Cut}.mkv" {
		t.Errorf("replaced edition leaves one space: %q", got)
	}
}
