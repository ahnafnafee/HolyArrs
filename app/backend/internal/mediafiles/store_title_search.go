package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"golang.org/x/text/unicode/norm"
)

var ErrTitleSearchQuery = errors.New("find by name accepts at most 256 characters and 16 words")

// TitleSelection restricts related batch reads to a search result. Its zero
// value keeps the ordinary whole-library queries free of an ID predicate.
type TitleSelection struct {
	ids  string
	kind string
}

// SelectTitleKind selects every Title of one kind, for a list too long to
// name by ID. An empty kind selects the whole Library.
func SelectTitleKind(kind string) TitleSelection { return TitleSelection{kind: kind} }

// Holds reports whether the selection can hold Titles of kind; a selection
// by ID may hold any.
func (s TitleSelection) Holds(kind string) bool { return s.kind == "" || s.kind == kind }

func SelectTitleIDs(titles []Title) TitleSelection {
	ids := make([]int64, len(titles))
	for i, t := range titles {
		ids[i] = t.ID
	}
	return SelectTitleIDList(ids)
}

func SelectTitleIDList(ids []int64) TitleSelection {
	data, _ := json.Marshal(ids) // []int64 always encodes.
	return TitleSelection{ids: string(data)}
}

func (s TitleSelection) HasIDs() bool { return s.kind == "" && s.ids != "" }

// And appends a predicate on a caller-supplied SQL column. One named binding
// can be reused in both arms of a UNION, even for large result sets.
func (s TitleSelection) And(column string) string {
	if s.kind != "" {
		return " AND " + column + " IN (SELECT id FROM titles WHERE kind = :title_kind)"
	}
	if s.ids == "" {
		return ""
	}
	return " AND " + column + " IN (SELECT value FROM json_each(:title_ids))"
}

func (s TitleSelection) Args() []any {
	if s.kind != "" {
		return []any{sql.Named("title_kind", s.kind)}
	}
	if s.ids == "" {
		return nil
	}
	return []any{sql.Named("title_ids", s.ids)}
}

// SearchTitles matches literal word prefixes in local names, original names, aliases and years.
func SearchTitles(ctx context.Context, s *database.Store, query string) ([]Title, error) {
	return SearchTitlesOfKind(ctx, s, query, "")
}

// SearchTitlesOfKind is SearchTitles narrowed to one kind (movie, show, artist) when kind is non-empty.
func SearchTitlesOfKind(ctx context.Context, s *database.Store, query, kind string) ([]Title, error) {
	return searchTitleRecords[Title](ctx, s, query, kind)
}

// TitlesWithIDs reads the Titles with these ids, narrowed to one kind when
// kind is non-empty, in the Library list's order. Removed titles are left
// out, as in SearchTitles.
func TitlesWithIDs(ctx context.Context, s *database.Store, ids []int64, kind string) ([]Title, error) {
	raw, _ := json.Marshal(ids)
	if kind != "" {
		return database.Select[Title](ctx, s.Reader(ctx), "titles", "state != 'removed' AND kind = ? AND id IN (SELECT value FROM json_each(?)) ORDER BY sort_name, id", kind, string(raw))
	}
	return database.Select[Title](ctx, s.Reader(ctx), "titles", "state != 'removed' AND id IN (SELECT value FROM json_each(?)) ORDER BY sort_name, id", string(raw))
}

func searchTitleRecords[T any](ctx context.Context, s *database.Store, query, kind string) ([]T, error) {
	if utf8.RuneCountInString(query) > 256 {
		return nil, ErrTitleSearchQuery
	}
	if strings.TrimSpace(query) == "" {
		if kind != "" {
			return database.Select[T](ctx, s.Reader(ctx), "titles", "state != 'removed' AND kind = ? ORDER BY sort_name, id", kind)
		}
		return database.Select[T](ctx, s.Reader(ctx), "titles", "state != 'removed' ORDER BY sort_name, id")
	}
	words := strings.FieldsFunc(norm.NFC.String(query), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
	// Combining marks stay with their word, but cannot form a word on their own.
	terms := words[:0]
	for _, word := range words {
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			terms = append(terms, word)
		}
	}
	words = terms
	if len(words) > 16 {
		return nil, ErrTitleSearchQuery
	}
	if len(words) == 0 {
		return []T{}, nil
	}
	for i, word := range words {
		// A quoted phrase keeps FTS operators and punctuation out of the query.
		words[i] = `"` + word + `"*`
	}
	if kind != "" {
		return database.Select[T](ctx, s.Reader(ctx), "titles",
			"state != 'removed' AND kind = ? AND id IN (SELECT rowid FROM title_search WHERE title_search MATCH ?) ORDER BY sort_name, id",
			kind, strings.Join(words, " AND "))
	}
	return database.Select[T](ctx, s.Reader(ctx), "titles",
		"state != 'removed' AND id IN (SELECT rowid FROM title_search WHERE title_search MATCH ?) ORDER BY sort_name, id",
		strings.Join(words, " AND "))
}

// RebuildTitleSearch repairs the index through the same bounded writer as edits.
func RebuildTitleSearch(ctx context.Context, s *database.Store) error {
	return s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM title_search"); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO title_search(rowid, name, sort_name, aliases, year)
			SELECT id, name, sort_name,
				trim(coalesce(original_name, '') || ' ' || coalesce((SELECT group_concat(value, ' ') FROM json_each(titles.aliases)), '')), year
			FROM titles`)
		return err
	})
}
