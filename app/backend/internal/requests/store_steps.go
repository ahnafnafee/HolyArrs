package requests

// Statements of steps.go. The text is the exact SQL the server runs.
const (
	stepOfSQL = `SELECT s.id, s.state, COALESCE(s.last_reason, ''), COALESCE(i.part_id, 0), i.last_searched_at
		FROM slots s JOIN items i ON i.id = s.item_id JOIN versions v ON v.id = s.version_id JOIN titles t ON t.id = i.title_id
		LEFT JOIN parts p ON p.id = i.part_id
		WHERE i.title_id = ? AND COALESCE(s.keep_up_to_date, i.keep_up_to_date = 1 AND v.keep_up_to_date = 1) = 1 AND i.dropped_at IS NULL AND t.state = 'active'
		AND (t.kind = 'movie' OR t.keep_up_to_date = 1)
		AND (i.part_id IS NULL OR ((p.keep_up_to_date = 1 OR s.keep_up_to_date = 1) AND p.dropped_at IS NULL AND (t.kind != 'artist' OR p.included = 1)))`
	// The same part of the title, but only what is missing and not kept up
	// to date (the slot, its item, Version, title or season switched off, or an
	// asked album left out of the artist).
	// IS 1, not = 1: a slot with no switch of its own (NULL) must not turn
	// the whole test NULL, which NOT would leave out.
	stepNotKeptSQL = `SELECT count(*)
		FROM slots s JOIN items i ON i.id = s.item_id JOIN versions v ON v.id = s.version_id JOIN titles t ON t.id = i.title_id
		LEFT JOIN parts p ON p.id = i.part_id
		WHERE i.title_id = ? AND s.state IN ('wanted', 'failed', 'rejected') AND i.dropped_at IS NULL AND t.state = 'active'
		AND (i.part_id IS NULL OR p.dropped_at IS NULL)
		AND NOT (COALESCE(s.keep_up_to_date, i.keep_up_to_date = 1 AND v.keep_up_to_date = 1, 0) = 1
			AND (t.kind = 'movie' OR t.keep_up_to_date IS 1)
			AND (i.part_id IS NULL OR ((p.keep_up_to_date IS 1 OR s.keep_up_to_date IS 1) AND (t.kind != 'artist' OR p.included IS 1))))`
	stepOfSQL2      = "v.four_k = 1"
	stepOfSQL3      = "SELECT next_run, enabled FROM schedules WHERE kind = 'search_missing'"
	searchQueuedSQL = `SELECT count(*) FROM jobs WHERE state IN ('queued', 'running') AND (
		dedupe_key IN (?, ?)
		OR (kind IN ('refresh_title', 'scan_title') AND json_extract(subject, '$.type') = 'title' AND json_extract(subject, '$.id') = ? AND params LIKE '%search%')`
)
