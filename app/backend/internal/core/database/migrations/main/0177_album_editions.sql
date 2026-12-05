-- An album may be kept more than once: next to the album itself, one row
-- per extra edition the person keeps (source_ids.edition is that edition's
-- MusicBrainz release id). Each row has its own tracks, folder and search.
DROP INDEX parts_album;
CREATE UNIQUE INDEX parts_album ON parts(title_id, json_extract(source_ids, '$.musicbrainz'), coalesce(json_extract(source_ids, '$.edition'), ''))
WHERE kind = 'album';
