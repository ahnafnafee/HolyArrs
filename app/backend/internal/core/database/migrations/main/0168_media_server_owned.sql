-- The movies and shows a Plex, Jellyfin or Emby server holds in the
-- libraries the owner counts as owned, by the ids the server matched them
-- to (ref is tmdb:1, tvdb:2 or imdb:tt3; one row per id) and the server's
-- own id for the item (item, so a title is counted once). Read on a
-- schedule, a whole pass per server, so a title gone from the server stops
-- counting. HolyArrs does not need the files. Create-only.
CREATE TABLE media_server_owned (
    media_server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('movie', 'show')),
    ref             TEXT NOT NULL,
    item            TEXT NOT NULL,
    read_at         TEXT NOT NULL,
    PRIMARY KEY (media_server_id, kind, ref)
);
CREATE INDEX media_server_owned_ref ON media_server_owned(kind, ref);
