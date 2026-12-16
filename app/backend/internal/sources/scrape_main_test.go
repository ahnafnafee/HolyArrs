package sources

import (
	"context"
	"os"
	"testing"
)

// No test reaches a real tracker: a Searcher without its own Scrape gets no answers.
func TestMain(m *testing.M) {
	defaultScrape = func(context.Context, []string, []string) []map[string]ScrapeCounts { return nil }
	statusURL = "" // no calls to the indexers website from tests
	os.Exit(m.Run())
}
