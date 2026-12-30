package mediafiles

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// StrandedTitle holds the columns needed to check whether a title has a usable Source.
type StrandedTitle struct {
	ID   int64
	Kind string
	Tags []string
}

// StrandedCopy holds the columns needed to check whether a copy has a usable Source.
type StrandedCopy struct {
	ID          int64
	PickRulesID int64
}

const (
	strandedVersionsSQL  = `SELECT id, title_id, pick_rules_id FROM versions WHERE keep_up_to_date = 1`
	strandedPickRulesSQL = `SELECT id, json_extract(body, '$.tags') FROM pick_rules`
)

// StrandedTitlesSQL returns the query used to load active, kept-up-to-date titles
// for the given number of title kinds.
func StrandedTitlesSQL(kindCount int) string {
	return `SELECT id, kind, tags FROM titles WHERE state = 'active' AND keep_up_to_date = 1 AND kind IN (?` +
		strings.Repeat(", ?", kindCount-1) + `)`
}

func decodeTagList(raw string) ([]string, error) {
	if raw == "" || raw == "[]" || raw == "null" {
		return nil, nil
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil, err
	}
	return tags, nil
}

// ListStrandedTitles loads the id, kind, and tags of active titles kept up to
// date for the given kinds.
func ListStrandedTitles(ctx context.Context, db *sql.DB, kinds []any) ([]StrandedTitle, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, StrandedTitlesSQL(len(kinds)), kinds...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StrandedTitle
	for rows.Next() {
		var ti StrandedTitle
		var rawTags string
		if err := rows.Scan(&ti.ID, &ti.Kind, &rawTags); err != nil {
			return nil, err
		}
		ti.Tags, err = decodeTagList(rawTags)
		if err != nil {
			return nil, err
		}
		out = append(out, ti)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, rows.Close()
}

// ListStrandedCopies groups kept-up-to-date copy ids and pick rule ids by title id.
func ListStrandedCopies(ctx context.Context, db *sql.DB) (map[int64][]StrandedCopy, error) {
	rows, err := db.QueryContext(ctx, strandedVersionsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	copies := map[int64][]StrandedCopy{}
	for rows.Next() {
		var titleID int64
		var c StrandedCopy
		if err := rows.Scan(&c.ID, &titleID, &c.PickRulesID); err != nil {
			return nil, err
		}
		copies[titleID] = append(copies[titleID], c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return copies, rows.Close()
}

// ListStrandedRuleTags maps each pick rules id to its configured tags.
func ListStrandedRuleTags(ctx context.Context, db *sql.DB) (map[int64][]string, error) {
	rows, err := db.QueryContext(ctx, strandedPickRulesSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ruleTags := map[int64][]string{}
	for rows.Next() {
		var id int64
		var raw sql.NullString
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if raw.Valid {
			tags, err := decodeTagList(raw.String)
			if err != nil {
				return nil, err
			}
			ruleTags[id] = tags
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ruleTags, rows.Close()
}
