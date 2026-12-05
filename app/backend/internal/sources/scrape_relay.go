package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// scrapeRelayEnv names a relay that asks the trackers for HolyArrs, from behind the VPN, so the checks never leave from the home address. A base URL like http://gluetun:8899. Unset: HolyArrs asks the trackers itself.
const scrapeRelayEnv = "HOLYARRS_SCRAPE_RELAY"

// trackerCheckEnv set to off stops the seeder check: no tracker is asked and every Release keeps the site's number.
const trackerCheckEnv = "HOLYARRS_TRACKER_CHECK"

func trackerCheckOn() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv(trackerCheckEnv)), "off")
}

const scrapeRelayWait = 8 * time.Second

// relayClient reaches the relay straight: the address is set by the operator, so it may be private, and the app-wide proxy is not used.
var relayClient = &http.Client{Timeout: scrapeRelayWait, Transport: func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return t
}()}

// scrapeFor is the scrape a Searcher without its own Scrape uses: the relay when one is set, else direct UDP.
func scrapeFor() ScrapeFunc {
	if base := strings.TrimSpace(os.Getenv(scrapeRelayEnv)); base != "" {
		return relayScrape(base)
	}
	return defaultScrape
}

// relayScrape asks the relay. When the relay fails in any way it gives no answers, so every torrent keeps the site's number; it never asks the trackers itself.
func relayScrape(base string) ScrapeFunc {
	return func(ctx context.Context, trackers, hashes []string) []map[string]ScrapeCounts {
		out, err := askRelay(ctx, strings.TrimRight(base, "/"), trackers, hashes)
		if err != nil {
			log.Printf("sources: seeder check relay: %v", err)
			return nil
		}
		return out
	}
}

type relayRequest struct {
	Trackers []string `json:"trackers"`
	Hashes   []string `json:"hashes"`
}

type relayResponse struct {
	Answers []struct {
		Tracker string `json:"tracker"`
		Counts  map[string]struct {
			Seeders   int `json:"seeders"`
			Leechers  int `json:"leechers"`
			Completed int `json:"completed"`
		} `json:"counts"`
	} `json:"answers"`
}

func askRelay(ctx context.Context, base string, trackers, hashes []string) ([]map[string]ScrapeCounts, error) {
	urls := make([]string, len(trackers))
	for i, t := range trackers {
		urls[i] = "udp://" + t + "/announce"
	}
	body, err := json.Marshal(relayRequest{Trackers: urls, Hashes: hashes})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, scrapeRelayWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/scrape", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := relayClient.Do(req)
	if err != nil { // the error text holds the address, so it is not logged
		return nil, &relayError{"could not be reached"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &relayError{"answered " + resp.Status}
	}
	var rr relayResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&rr); err != nil {
		return nil, &relayError{"sent an answer that could not be read"}
	}
	var out []map[string]ScrapeCounts
	for _, a := range rr.Answers {
		m := map[string]ScrapeCounts{}
		for h, c := range a.Counts {
			m[strings.ToLower(h)] = ScrapeCounts{Seeders: c.Seeders, Completed: c.Completed, Leechers: c.Leechers}
		}
		out = append(out, m)
	}
	return out, nil
}

type relayError struct{ msg string }

func (e *relayError) Error() string { return "the relay " + e.msg }
