-- The media server accounts (Jellyfin, Emby) and Plex shares HolyArrs made
-- through an invite. Only these may be turned off again. A removed invite
-- keeps its rows, so invite_hash has no foreign key.
CREATE TABLE invite_accounts (
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    server_id   INTEGER NOT NULL,
    external_id TEXT NOT NULL,
    invite_hash TEXT NOT NULL,
    off_at      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, server_id)
);
CREATE INDEX invite_accounts_hash ON invite_accounts(invite_hash);

-- The existing account on the server whose settings a new one starts with.
ALTER TABLE invites ADD COLUMN media_copy_from TEXT NOT NULL DEFAULT '';
