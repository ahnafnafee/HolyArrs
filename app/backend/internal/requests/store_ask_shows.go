package requests

import "time"

// Statements of ask_shows.go. The text is the exact SQL the server runs.
const (
	askShowSQL        = "SELECT keep_up_to_date, new_parts_policy, season_choice FROM titles WHERE id = ?"
	askShowSQL2       = "INSERT INTO ask_people (ask_id, user_id, asked_at, counted) VALUES (?, ?, ?, 1)"
	joinWiderWithSQL  = "SELECT count(*) FROM ask_people WHERE ask_id = ? AND user_id = ?"
	joinWiderWithSQL2 = "INSERT INTO ask_people (ask_id, user_id, asked_at, counted) VALUES (?, ?, ?, 1)"
	regularSeasonsSQL = "SELECT number FROM parts WHERE title_id = ? AND kind = 'season' AND number > 0 AND dropped_at IS NULL ORDER BY number"
	notKeptSQL        = "SELECT keep_up_to_date, new_parts_policy = 'all', metadata_source FROM titles WHERE id = ?"
	notKeptSQL2       = "SELECT keep_up_to_date FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?"
	showReadySQL      = `SELECT count(*), coalesce(sum(CASE WHEN s.state IN ('in_library', 'better_wanted') THEN 1 ELSE 0 END), 0)
		FROM items i JOIN parts p ON p.id = i.part_id
		LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = ?
		WHERE i.title_id = ? AND i.kind = 'episode' AND i.dropped_at IS NULL AND (`
	switchedOffSQL = `SELECT NOT t.keep_up_to_date OR EXISTS (SELECT 1 FROM parts p
		LEFT JOIN items i ON i.part_id = p.id AND i.kind = 'episode' AND i.dropped_at IS NULL AND json_extract(i.numbers, '$.episode') = ?1
		WHERE p.title_id = t.id AND p.kind = 'season' AND p.number = ?2 AND (?1 < 0 OR NOT p.keep_up_to_date OR NOT i.keep_up_to_date)) FROM titles t WHERE t.id = ?3`
	addShowForAskSQL = "SELECT keep_up_to_date FROM titles WHERE id = ?"
	// Also off: an episode of it that is off and has no file in some Version.
	addShowForAskSQL2 = `SELECT keep_up_to_date AND NOT EXISTS (SELECT 1 FROM items i JOIN slots s ON s.item_id = i.id
		LEFT JOIN files f ON f.id = s.file_id AND f.state = 'present'
		WHERE i.part_id = parts.id AND i.kind = 'episode' AND i.dropped_at IS NULL AND NOT i.keep_up_to_date AND f.id IS NULL)
		FROM parts WHERE title_id = ? AND kind = 'season' AND number = ?`
	readyShowsSQL = `kind = 'show' AND state = 'approved' AND title_id IS NOT NULL AND future_only = 0
		AND EXISTS (SELECT 1 FROM items i CROSS JOIN slots sl ON sl.item_id = i.id WHERE i.title_id = asks.title_id AND sl.state IN ('in_library', 'better_wanted'))
		ORDER BY id`
)

// stillAiring is how long after its latest episode a season of a show that
// has not ended counts as still airing: some sources list an episode only
// days before it airs.
const stillAiring = 30 * 24 * time.Hour

// ownedSeasonSQL counts, in a season of a show, the episodes with a file on
// disk in the Version, those without one that aired, those without one that
// did not (or have no air date), and, unless the show ended, those that aired
// within stillAiring; last, those without one that are switched off.
// ownedEpisodeSQL does the same for one episode of it.
const (
	ownedSeasonSQL = `SELECT count(f.id), coalesce(sum(f.id IS NULL AND i.air_date <= ?), 0),
	coalesce(sum(f.id IS NULL AND (i.air_date IS NULL OR i.air_date > ?)), 0),
	coalesce(sum(t.status <> 'ended' AND i.air_date > ? AND i.air_date <= ?), 0),
	coalesce(sum(f.id IS NULL AND NOT i.keep_up_to_date), 0)
	FROM parts p JOIN titles t ON t.id = p.title_id JOIN items i ON i.part_id = p.id
	LEFT JOIN slots s ON s.item_id = i.id AND s.version_id = ?
	LEFT JOIN files f ON f.id = s.file_id AND f.state = 'present'
	WHERE p.title_id = ? AND p.kind = 'season' AND p.number = ? AND i.kind = 'episode' AND i.dropped_at IS NULL`
	ownedEpisodeSQL = ownedSeasonSQL + ` AND json_extract(i.numbers, '$.episode') = ?`
)
