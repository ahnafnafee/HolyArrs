-- Issue #774: a requested movie or show becomes the requester's Jellyfin or
-- Emby favourite once it arrives. A row in media_favourite_people means the
-- person turned it on; since keeps titles that arrived before that out.
CREATE TABLE IF NOT EXISTS media_favourite_people (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    since   TEXT NOT NULL
);

-- One row per title handled, so a favourite the person takes off stays off.
-- marked is 0 when the title was their favourite already: HolyArrs never takes
-- that one away.
CREATE TABLE IF NOT EXISTS media_favourites (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    server_id  INTEGER NOT NULL,
    title_id   INTEGER NOT NULL,
    ask_id     INTEGER NOT NULL,
    account_id TEXT NOT NULL,
    item_id    TEXT NOT NULL,
    marked     INTEGER NOT NULL,
    added_at   TEXT NOT NULL,
    PRIMARY KEY (user_id, server_id, title_id)
);
