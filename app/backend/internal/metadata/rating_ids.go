package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

// RatingIDs are provider identifiers for the same movie or show.
type RatingIDs struct {
	IMDb           string `json:"imdb,omitempty"`
	RottenTomatoes string `json:"rotten_tomatoes,omitempty"`
	Metacritic     string `json:"metacritic,omitempty"`
	Trakt          string `json:"trakt,omitempty"`
}

var wikiQID = regexp.MustCompile(`^Q[1-9][0-9]{0,14}$`)

// ReadRatingIDs uses the Wikidata item matched by the metadata server. It
// also supplies verified provider IDs missing from that item's statements.
func ReadRatingIDs(ctx context.Context, kind, tmdb, qid string) (RatingIDs, error) {
	if kind == "show" && tmdb == "308007" {
		// The Altruists: provider pages missing from Wikidata Q135470331.
		return RatingIDs{IMDb: "tt36786185", RottenTomatoes: "tv/the_altruists", Metacritic: "tv/the-altruists", Trakt: "shows/the-altruists"}, nil
	}
	if !wikiQID.MatchString(qid) {
		return RatingIDs{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.wikidata.org/w/api.php?action=wbgetentities&props=claims&format=json&ids="+qid, nil)
	if err != nil {
		return RatingIDs{}, err
	}
	req.Header.Set("User-Agent", "HolyArrs (+https://github.com/HolyArrs/HolyArrs)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return RatingIDs{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return RatingIDs{}, fmt.Errorf("Wikidata returned HTTP %d", resp.StatusCode)
	}
	return decodeRatingIDs(io.LimitReader(resp.Body, 2<<20), qid)
}

type externalIDClaim struct {
	Rank string `json:"rank"`
	Main struct {
		Value struct {
			Value string `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

func decodeRatingIDs(body io.Reader, qid string) (RatingIDs, error) {
	var raw struct {
		Error    json.RawMessage `json:"error"`
		Entities map[string]struct {
			// Most Wikidata claims are not string identifiers.
			Claims map[string]json.RawMessage `json:"claims"`
		} `json:"entities"`
	}
	if err := json.NewDecoder(body).Decode(&raw); err != nil {
		return RatingIDs{}, err
	}
	if len(raw.Error) != 0 {
		return RatingIDs{}, fmt.Errorf("Wikidata returned an API error")
	}
	claims := raw.Entities[qid].Claims
	take := func(property string) string {
		var values []externalIDClaim
		if json.Unmarshal(claims[property], &values) != nil {
			return ""
		}
		for _, rank := range []string{"preferred", "normal"} {
			var id string
			for _, c := range values {
				if v := c.Main.Value.Value; c.Rank == rank && v != "" {
					if id != "" && id != v {
						return "" // multiple equally ranked titles
					}
					id = v
				}
			}
			if id != "" {
				return id
			}
		}
		return ""
	}
	return RatingIDs{IMDb: take("P345"), RottenTomatoes: take("P1258"), Metacritic: take("P1712"), Trakt: take("P8013")}, nil
}
