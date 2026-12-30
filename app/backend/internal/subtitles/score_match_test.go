package subtitles

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/subtitles/sites"
)

func states(s Score) map[string]string {
	out := map[string]string{}
	for _, p := range s.Parts {
		out[p.Name] = p.State
	}
	return out
}

var lantern = Video{Kind: "movie", Title: "The Lantern", Year: 2010, ReleaseName: "The.Lantern.2010.1080p.BluRay.x264-GRP", FPS: 23.976}

// A file hash match says the subtitle was timed to these very bytes, so it
// counts for every release detail, even with no release name at all.
func TestScore_HashMatch(t *testing.T) {
	w := Want{Language: "en", HearingImpaired: HINormal}
	s := ScoreCandidate(lantern, w, sites.Candidate{MatchedByID: true, HashMatch: true})
	if s.Total != 100 || states(s)["hash"] != StateMatch || states(s)["group"] != StateMatch {
		t.Fatalf("hash: %d %+v", s.Total, s.Parts)
	}
	ep := Video{Kind: "episode", Title: "Quiet Harbour", Season: 1, Episode: 2, ReleaseName: "x"}
	if s := ScoreCandidate(ep, w, sites.Candidate{MatchedByID: true, HashMatch: true, Season: 1, Episode: 3}); s.Refused != "wrong episode" {
		t.Fatalf("hash must not hide a wrong episode: %+v", s)
	}
}

// Unknown details are told apart from conflicting ones.
func TestScore_States(t *testing.T) {
	w := Want{Language: "en", HearingImpaired: HINormal}
	s := ScoreCandidate(lantern, w, sites.Candidate{MatchedByID: true, ReleaseNames: []string{"The.Lantern.2010.WEB"}, FPS: 25})
	for part, want := range map[string]string{"group": StateUnknown, "resolution": StateUnknown, "source": StateMismatch, "edition": StateMatch, "sync": StateMismatch} {
		if got := states(s)[part]; got != want {
			t.Errorf("%s: %q, want %q", part, got, want)
		}
	}
	s = ScoreCandidate(lantern, w, sites.Candidate{MatchedByID: true})
	for _, part := range []string{"group", "source", "edition", "sync"} {
		if got := states(s)[part]; got != StateUnknown {
			t.Errorf("no release name, %s: %q", part, got)
		}
	}
	// One side naming a cut and the other not is unknown; two cuts conflict.
	v := lantern
	v.ReleaseName = "The.Lantern.2010.Extended.1080p.BluRay.x264-GRP"
	if got := states(ScoreCandidate(v, w, sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.1080p.BluRay.x264-GRP"}}))["edition"]; got != StateUnknown {
		t.Errorf("one edition: %q", got)
	}
	if got := states(ScoreCandidate(v, w, sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.Directors.Cut.1080p.BluRay.x264-GRP"}}))["edition"]; got != StateMismatch {
		t.Errorf("two editions: %q", got)
	}
	// An edition tag's own wording is the same cut (#3007).
	v.ReleaseName = "The Lantern (2010) {edition-The Director's Cut} 1080p BluRay"
	if got := states(ScoreCandidate(v, w, sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.Directors.Cut.1080p.BluRay.x264-GRP"}}))["edition"]; got != StateMatch {
		t.Errorf("tagged edition: %q", got)
	}
}

// A transcoded copy from the same source and cut passes without the same
// codec, group or a provider's optional details, while a different source
// does not.
func TestScore_TimingOverCodec(t *testing.T) {
	w := Want{Language: "en", HearingImpaired: HINormal}
	pass := DefaultSettings().PassMark("movie")
	v := lantern
	v.ReleaseName = "The.Lantern.2010.1080p.BluRay.x265-GRP"
	same := ScoreCandidate(v, w, sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.720p.BluRay.x264-OTHER"}})
	if same.Total < pass {
		t.Errorf("same source: %d %+v", same.Total, same.Parts)
	}
	other := ScoreCandidate(v, w, sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.1080p.WEB.x265-OTHER"}})
	if other.Total >= pass {
		t.Errorf("other source: %d %+v", other.Total, other.Parts)
	}
	// A trusted uploader is not evidence of timing, so it adds nothing.
	c := sites.Candidate{ReleaseNames: []string{"The.Lantern.2010.720p.BluRay.x264-OTHER"}}
	trusted := c
	trusted.Trusted = true
	if a, b := ScoreCandidate(v, w, c).Total, ScoreCandidate(v, w, trusted).Total; a != b {
		t.Errorf("trusted changed the score: %d %d", a, b)
	}
}

func TestRank_HashBeforeTrust(t *testing.T) {
	cs := []Scored{
		{Candidate: sites.Candidate{Key: "a", Trusted: true}, Score: Score{Total: 100}},
		{Candidate: sites.Candidate{Key: "b", HashMatch: true}, Score: Score{Total: 100}, Order: 1},
	}
	Rank(cs)
	if cs[0].Key != "b" {
		t.Fatalf("order %s %s", cs[0].Key, cs[1].Key)
	}
}
