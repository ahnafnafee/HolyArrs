package subtitles

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Source is one subtitle a copy has now: a track inside the video or a file
// beside it. The copy's details name where each language comes from.
type Source struct {
	Language        string `json:"language"`
	Place           string `json:"place"`  // built_in or beside
	Origin          string `json:"origin"` // found, fetched or by_hand
	Site            string `json:"site,omitempty"`
	Codec           string `json:"codec,omitempty"`
	Forced          bool   `json:"forced"`
	HearingImpaired bool   `json:"hearing_impaired"`
}

// AddPresent adds each File's present subtitles to its media facts, which
// name only the tracks inside the video: their languages join
// subtitle_languages, and subtitle_sources lists them all. It changes what is
// shown, never what is stored. Tracks of a video that was replaced since the
// last look are left out until the next one lists the new ones.
func AddPresent(ctx context.Context, q database.Lister, files ...*mediafiles.File) error {
	type fileFacts struct {
		ID        int64          `json:"id"`
		UpdatedAt string         `json:"updated_at"`
		MediaInfo map[string]any `json:"media_info"`
	}
	facts := make([]fileFacts, 0, len(files))
	for _, f := range files {
		facts = append(facts, fileFacts{f.ID, database.FormatTime(f.UpdatedAt), map[string]any{
			"inspection_size": f.MediaInfo["inspection_size"], "inspection_modified": f.MediaInfo["inspection_modified"]}})
	}
	if len(facts) == 0 {
		return nil
	}
	list, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	rows, err := q.QueryContext(ctx, `WITH f AS (SELECT value ->> '$.id' AS id, value ->> '$.updated_at' AS updated_at, value -> '$.media_info' AS media_info FROM json_each(?))
		SELECT s.file_id, s.language, s.place, s.origin, COALESCE(s.site_name, ''), COALESCE(s.codec, ''), s.forced, s.hearing_impaired
		FROM f JOIN subtitles s ON s.file_id = f.id LEFT JOIN subtitle_looks l ON l.file_id = s.file_id
		WHERE s.state = 'present' AND (s.place = 'beside' OR s.place = 'built_in' AND NOT `+videoReplaced+`)
		ORDER BY s.file_id, s.place = 'beside', s.language, s.forced, s.hearing_impaired, s.id`, string(list))
	if err != nil {
		return err
	}
	defer rows.Close()
	// The subtitle panel, which names sites, is for people who manage the Library.
	who, signedIn := webserver.From(ctx)
	hideSite := signedIn && !who.Has(webserver.PermManageLibrary)
	found := map[int64][]Source{}
	for rows.Next() {
		var id int64
		var s Source
		if err := rows.Scan(&id, &s.Language, &s.Place, &s.Origin, &s.Site, &s.Codec, &s.Forced, &s.HearingImpaired); err != nil {
			return err
		}
		if hideSite {
			s.Site = ""
		}
		s.Language = strings.ToLower(s.Language)
		found[id] = append(found[id], s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range files {
		src := found[f.ID]
		if len(src) == 0 {
			continue
		}
		var langs []string
		add := func(l string) {
			if l = strings.ToLower(strings.TrimSpace(l)); l != "" && !slices.Contains(langs, l) {
				langs = append(langs, l)
			}
		}
		// Facts from older versions keep the languages under "subtitles", as a list or "en/fr".
		for _, key := range []string{"subtitle_languages", "subtitles"} {
			switch v := f.MediaInfo[key].(type) {
			case []any:
				for _, x := range v {
					if s, ok := x.(string); ok {
						add(s)
					}
				}
			case []string:
				for _, s := range v {
					add(s)
				}
			case string:
				for _, s := range strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == ',' }) {
					add(s)
				}
			}
		}
		for _, s := range src {
			add(s.Language)
		}
		// A copy: batched reads share the map between views.
		info := maps.Clone(f.MediaInfo)
		if info == nil {
			info = map[string]any{}
		}
		info["subtitle_languages"], info["subtitle_sources"] = langs, src
		f.MediaInfo = info
	}
	return nil
}
