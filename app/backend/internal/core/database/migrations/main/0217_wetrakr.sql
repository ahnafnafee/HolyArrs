-- Issue #1987: WeTrakr watchlist sync. Each person signs in with WeTrakr
-- (with the owner's WeTrakr app key) and turns on what they want: what they
-- ask for is added to their WeTrakr watchlist, and titles on that watchlist
-- are asked for as them. Only new tables, so the step can run again safely.

-- One row per person: their sign-in (tokens in the secrets vault), their
-- switches and their last read. stamp_movies and stamp_shows are WeTrakr's
-- "watchlist last changed" times at that read, so an unchanged watchlist is
-- not read again.
CREATE TABLE IF NOT EXISTS wetrakr_people (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    tokens_secret INTEGER,
    username      TEXT NOT NULL DEFAULT '',
    expires_at    TEXT NOT NULL DEFAULT '',
    movies        INTEGER NOT NULL DEFAULT 0,
    shows         INTEGER NOT NULL DEFAULT 0,
    add_requested INTEGER NOT NULL DEFAULT 0,
    stamp_movies  TEXT NOT NULL DEFAULT '',
    stamp_shows   TEXT NOT NULL DEFAULT '',
    checked_at    TEXT,
    error         TEXT NOT NULL DEFAULT ''
);

-- What was seen on each person's watchlist and what was done with it, so
-- each title is acted on once. state is as in plex_watchlist_items.
CREATE TABLE IF NOT EXISTS wetrakr_items (
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    wetrakr_key TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('movie', 'show')),
    name        TEXT NOT NULL DEFAULT '',
    year        INTEGER,
    state       TEXT NOT NULL,
    ask_id      INTEGER REFERENCES asks(id) ON DELETE SET NULL,
    note        TEXT NOT NULL DEFAULT '',
    tries       INTEGER NOT NULL DEFAULT 0,
    seen_at     TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (user_id, wetrakr_key)
);
CREATE INDEX IF NOT EXISTS wetrakr_items_seen ON wetrakr_items(user_id, seen_at);

-- What HolyArrs itself put on a watchlist, so a turned-down or taken-back
-- ask removes only that. ids is the JSON sent to WeTrakr.
CREATE TABLE IF NOT EXISTS wetrakr_added (
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ask_id   INTEGER NOT NULL,
    ref      TEXT NOT NULL,
    ids      TEXT NOT NULL,
    added_at TEXT NOT NULL,
    PRIMARY KEY (user_id, ask_id)
);

INSERT INTO schedules (created_at, created_by, updated_at, updated_by, kind, every_seconds, enabled) VALUES
    (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{"kind":"system"}', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{"kind":"system"}', 'sync_wetrakr_watchlists', 900, 1)
ON CONFLICT (kind) DO NOTHING;
