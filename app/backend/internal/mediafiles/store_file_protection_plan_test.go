package mediafiles

import (
	"context"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

func TestFilePathLookupsUseActivePathIndex(t *testing.T) {
	s, err := database.Open(t.TempDir(), database.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	cases := []struct {
		name string
		sql  string
		args []any
		scan bool // may read a whole table
	}{
		{
			name: "insertFoundDelete",
			sql:  insertFoundDeleteSQL,
			args: []any{"Movie (2024)/Movie (2024).mkv", "Movie (2024)/Movie (2024).mkv", int64(1)},
			scan: true,
		},
		{
			name: "presentFileAt",
			sql:  presentFileAtSQL,
			args: []any{"Movie (2024)/Movie (2024).mkv", "Movie (2024)/Movie (2024).mkv"},
		},
		{
			name: "neighbourFiles",
			sql:  neighbourFiles,
			args: []any{int64(1), int64(1), "Movie (2024)"},
		},
		{
			name: "fileOfOthers",
			sql:  fileOfOthers,
			args: []any{"Movie (2024)/Movie (2024).mkv", true, int64(1), int64(1), int64(0)},
		},
		{
			name: "filesOfOthers",
			sql:  filesOfOthers,
			args: []any{"[1,2]"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := s.Read().QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+tc.sql, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var details []string
			for rows.Next() {
				var id, parent, unused int
				var detail string
				if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
					t.Fatal(err)
				}
				details = append(details, detail)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			plan := strings.Join(details, "; ")
			if !strings.Contains(plan, "files_active_path") {
				t.Fatalf("expected files_active_path index in plan, got: %s", plan)
			}
			if !tc.scan && strings.Contains(strings.ReplaceAll(plan, "SCAN j ", ""), "SCAN ") {
				t.Fatalf("reads a whole table: %s", plan)
			}
		})
	}
}
