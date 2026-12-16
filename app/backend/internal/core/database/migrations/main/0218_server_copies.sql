-- The quality of the copies a media server holds in its owned libraries, by
-- the ids the server matched them to (one row per id). season and episode
-- are 0 for a movie. name is the file's name on the server; media_info has
-- the keys the file inspection writes. Read whole per server with the owned
-- titles. Create-only.
CREATE TABLE server_copies (
    media_server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('movie', 'show')),
    ref             TEXT NOT NULL,
    season          INTEGER NOT NULL,
    episode         INTEGER NOT NULL,
    name            TEXT NOT NULL,
    media_info      TEXT NOT NULL,
    PRIMARY KEY (media_server_id, kind, ref, season, episode)
);
CREATE INDEX server_copies_ref ON server_copies(kind, ref, season, episode);

-- Titles added to get a better copy than the media server holds: only a
-- Release better than that copy is taken while the title has no File.
CREATE TABLE server_upgrades (
    title_id INTEGER PRIMARY KEY REFERENCES titles(id) ON DELETE CASCADE
);
