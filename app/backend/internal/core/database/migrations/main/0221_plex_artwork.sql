-- Poster and background sync with Plex: what was last copied for each Plex
-- item and kind, so a picture is copied again only when it changed. mark is
-- the source picture's address; pinned rows are Plex's pictures shown in
-- HolyArrs, which a metadata refresh must not replace. Add-only.
CREATE TABLE media_artwork (
    media_server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    rating_key      TEXT NOT NULL,
    kind            TEXT NOT NULL,
    title_id        INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    mark            TEXT NOT NULL,
    name            TEXT NOT NULL DEFAULT '',
    pinned          INTEGER NOT NULL DEFAULT 0,
    updated_at      TEXT NOT NULL,
    PRIMARY KEY (media_server_id, rating_key, kind)
);
CREATE INDEX media_artwork_title ON media_artwork(title_id, kind);

-- A refresh writes the metadata source's background back; Plex's stays.
CREATE TRIGGER media_artwork_keeps_backdrop AFTER UPDATE OF backdrop ON titles
WHEN EXISTS (SELECT 1 FROM media_artwork WHERE title_id = new.id AND kind = 'backdrop' AND pinned = 1
    AND '/api/v1/artwork/' || name != new.backdrop)
BEGIN
    UPDATE titles SET backdrop = (SELECT '/api/v1/artwork/' || name FROM media_artwork
        WHERE title_id = new.id AND kind = 'backdrop' AND pinned = 1 LIMIT 1) WHERE id = new.id;
END;
