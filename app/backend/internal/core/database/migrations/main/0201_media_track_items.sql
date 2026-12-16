-- The items a default tracks pass has already looked at on a media server,
-- one row per server and item, with the stamp the server gave the item then
-- and the languages it was looked at for. An item whose stamp has not moved
-- since, for the same languages, costs no request on the next pass.
CREATE TABLE media_track_items (
    media_server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    item_key        TEXT NOT NULL,
    stamp           TEXT NOT NULL,
    choice          TEXT NOT NULL,
    looked_at       TEXT NOT NULL,
    PRIMARY KEY (media_server_id, item_key)
);
