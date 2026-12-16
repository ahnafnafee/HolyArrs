package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

func TestSourceUseForMappedFromProviderFlags(t *testing.T) {
	l := newMoveLabWith(t, func(_, sonarr, _ *Snapshot) {
		sonarr.Indexers = []Provider{
			{
				Name: "SearchOnly", Kind: "Torznab", Enabled: true, Priority: 25, Protocol: "torrent",
				Settings: map[string]any{
					"baseUrl":                    "http://idx.example/api",
					"link.enablerss":             false,
					"link.enableautomaticsearch": true,
					"link.enableinteractivesearch": false,
				},
			},
			{
				Name: "RSSFeed", Kind: "TorrentRssIndexer", Enabled: true, Priority: 25, Protocol: "torrent",
				Settings: map[string]any{
					"feedUrl":        "http://rss.example/feed",
					"link.enablerss": false,
				},
			},
		}
	})
	mv := l.move(t, Choices{})
	if mv.State != "done" {
		t.Fatalf("move %s", mv.State)
	}
	var raw string
	if err := l.st.Read().QueryRow("SELECT use_for FROM sources WHERE name = 'SearchOnly'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var use domain.SourceUse
	if err := json.Unmarshal([]byte(raw), &use); err != nil {
		t.Fatal(err)
	}
	if use.Feed || !use.AutoSearch || use.HandSearch {
		t.Fatalf("SearchOnly use_for = %+v", use)
	}
	if err := l.st.Read().QueryRow("SELECT use_for FROM sources WHERE name = 'RSSFeed'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &use); err != nil {
		t.Fatal(err)
	}
	if use.Feed || use.AutoSearch || use.HandSearch {
		t.Fatalf("RSSFeed use_for = %+v", use)
	}
}

func TestMoveShowMonitoredSeasonsIgnoreDefaultSeasonChoiceNone(t *testing.T) {
	saved := cunkSeasons
	cunkSeasons = []Season{{Number: 0, Monitored: false}, {Number: 1, Monitored: true}}
	t.Cleanup(func() { cunkSeasons = saved })

	sh := cunk(cunkSonarr)
	sh.Seasons = []metadata.Season{{Number: 0}, {Number: 1}}
	l, _ := cunkSetup(t, cunkSonarr, []metadata.Show{sh}, "Season 01/Cunk.on.Earth.S01E01.1080p.WEB.mkv")

	// Even when the owner's default season choice is "none", monitored seasons
	// from Sonarr must come over kept up to date.
	if err := l.st.Write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
			VALUES ('what_to_pick', 'show_season_choice', 'none', '2026-10-01T00:00:00Z', '{}', '2026-10-01T00:00:00Z', '{}')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	mv := l.move(t, Choices{})
	if mv.State != "done" {
		t.Fatalf("move %s", mv.State)
	}
	var s0, s1 bool
	if err := l.st.Read().QueryRow(`SELECT keep_up_to_date FROM parts WHERE kind = 'season' AND number = 0`).Scan(&s0); err != nil {
		t.Fatal(err)
	}
	if err := l.st.Read().QueryRow(`SELECT keep_up_to_date FROM parts WHERE kind = 'season' AND number = 1`).Scan(&s1); err != nil {
		t.Fatal(err)
	}
	if s0 {
		t.Fatal("unmonitored season 0 should stay off")
	}
	if !s1 {
		t.Fatal("monitored season 1 should be kept up to date even when default SeasonChoice is none")
	}
}
