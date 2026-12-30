package downloads

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestDownloadsStateAndExternalIDQueryPlans(t *testing.T) {
	t.Parallel()
	s := openMatchTestStore(t)

	cases := []struct {
		name      string
		query     string
		args      []any
		wantIndex string
	}{
		{
			name:      "syncActiveCount",
			query:     syncActiveCountSQL,
			args:      []any{1},
			wantIndex: "downloads_downloader_active",
		},
		{
			name:      "syncFollowing",
			query:     syncFollowingSQL,
			args:      []any{1},
			wantIndex: "downloads_downloader_active",
		},
		{
			name:      "seedCandidates",
			query:     "SELECT id FROM downloads WHERE " + seedCandidatesWhere,
			args:      []any{removalAfterSeeding},
			wantIndex: "downloads_downloader_finished",
		},
		{
			name:      "seedRefused",
			query:     seedRefusedSQL,
			args:      []any{removalAfterSeeding},
			wantIndex: "downloads_downloader_finished",
		},
		{
			name:      "deadCandidates",
			query:     "SELECT id FROM downloads WHERE " + deadCandidatesWhere,
			args:      nil,
			wantIndex: "downloads_downloader_active",
		},
		{
			name:      "matchOwnDownload",
			query:     matchOwnDownloadSQL,
			args:      []any{1, "abc"},
			wantIndex: "downloads_downloader_lower_external_id",
		},
		{
			name:      "removedByUs",
			query:     removedByUsSQL,
			args:      []any{1, "abc", "2026-01-01T00:00:00Z"},
			wantIndex: "downloads_downloader_lower_external_id",
		},
		{
			name:      "ownPeople",
			query:     ownPeopleSQL,
			args:      []any{1, `["abc"]`},
			wantIndex: "(downloader_id=? AND external_id=?)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+tc.query, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()

			var lines []string
			for rows.Next() {
				var id, parent, notused int
				var detail string
				if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
					t.Fatal(err)
				}
				lines = append(lines, fmt.Sprintf("%d|%d|%d|%s", id, parent, notused, detail))
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}

			plan := strings.Join(lines, "\n")
			t.Log(plan)

			if !strings.Contains(plan, tc.wantIndex) {
				t.Fatalf("missing %s in query plan:\n%s", tc.wantIndex, plan)
			}
		})
	}
}
