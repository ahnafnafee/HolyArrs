-- A Lidarr import run again could add an artist that was already here
-- (#1552): each run left one more copy with the same MusicBrainz id in the
-- same folder. Each extra copy is marked deleted, as deleting it by hand
-- would: the copy that holds files is kept (else the first one). A copy is
-- left alone when it holds files of its own, is downloading, or anything
-- else points at it (a request, a follow, a tag, a label, watch state).

-- artist_copy_merges keeps a record of each copy marked deleted here.
CREATE TABLE artist_copy_merges (
    dup  INTEGER NOT NULL PRIMARY KEY,
    keep INTEGER NOT NULL
);

INSERT INTO artist_copy_merges (dup, keep)
WITH live AS (
    SELECT t.id, lower(json_extract(t.source_ids, '$.musicbrainz')) AS mbid, v.library_folder_id AS lf, lower(v.folder_name) AS folder,
        (SELECT count(*) FROM files f JOIN versions fv ON fv.id = f.version_id WHERE fv.title_id = t.id AND f.state = 'present') AS present
    FROM titles t JOIN versions v ON v.title_id = t.id AND v.is_main = 1
    WHERE t.kind = 'artist' AND t.state != 'removed' AND coalesce(json_extract(t.source_ids, '$.musicbrainz'), '') != ''
),
ranked AS (
    SELECT l.*, row_number() OVER (PARTITION BY mbid, lf, folder ORDER BY present DESC, id) AS n,
        first_value(id) OVER (PARTITION BY mbid, lf, folder ORDER BY present DESC, id) AS keep
    FROM live l
)
SELECT r.id, r.keep FROM ranked r JOIN titles t ON t.id = r.id
WHERE r.n > 1 AND r.present = 0 AND t.why_added = 'import'
    AND NOT EXISTS (SELECT 1 FROM slots s JOIN items i ON i.id = s.item_id WHERE i.title_id = r.id
        AND (s.active_download_id IS NOT NULL OR s.held_release_id IS NOT NULL OR s.file_id IS NOT NULL))
    AND NOT EXISTS (SELECT 1 FROM asks WHERE title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM follows WHERE title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM client_links WHERE title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM dl_match_queue WHERE linked_title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM watch_state WHERE title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM media_labels WHERE title_id = r.id)
    AND NOT EXISTS (SELECT 1 FROM compat_title_tags WHERE title_id = r.id);

UPDATE titles SET state = 'removed', keep_up_to_date = 0, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), updated_by = '{"kind":"system"}'
WHERE id IN (SELECT dup FROM artist_copy_merges);
UPDATE slots SET state = 'removed', last_reason = 'the artist was a copy from an earlier import'
WHERE item_id IN (SELECT id FROM items WHERE title_id IN (SELECT dup FROM artist_copy_merges));
UPDATE versions SET keep_up_to_date = 0 WHERE title_id IN (SELECT dup FROM artist_copy_merges);
