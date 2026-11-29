package metadata

import (
	"strings"
	"testing"
)

func TestDecodeRatingIDsChoosesUnambiguousClaims(t *testing.T) {
	got, err := decodeRatingIDs(strings.NewReader(`{"entities":{"Q1":{"claims":{
		"P345":[{"rank":"normal","mainsnak":{"datavalue":{"value":"tt1234567"}}}],
		"P1258":[{"rank":"normal","mainsnak":{"datavalue":{"value":"m/other"}}},{"rank":"preferred","mainsnak":{"datavalue":{"value":"m/title"}}}],
		"P1712":[{"rank":"deprecated","mainsnak":{"datavalue":{"value":"movie/old"}}}],
		"P8013":[{"rank":"normal","mainsnak":{"datavalue":{"value":"movies/title"}}},{"rank":"normal","mainsnak":{"datavalue":{"value":"movies/other"}}}],
		"P31":[{"rank":"normal","mainsnak":{"datavalue":{"value":{"id":"Q2"}}}}]
	}}}}`), "Q1")
	if want := (RatingIDs{IMDb: "tt1234567", RottenTomatoes: "m/title"}); err != nil || got != want {
		t.Fatalf("rating IDs = %+v, %v; want %+v", got, err, want)
	}
}
