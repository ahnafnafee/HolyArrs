-- holyarrs:foreign-key-rebuild
-- Widen the media server kind check to add plugin servers, keeping every id
-- so watch state, tracks, owned titles and Plex labels stay linked. Widen the
-- linked account provider check too, so the owner can link a person to an
-- account on a plugin server ("plugin:" and the plugin's id).

CREATE TABLE media_servers_new (
    id              INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name            TEXT NOT NULL UNIQUE COLLATE NOCASE,
    kind            TEXT NOT NULL CHECK (kind IN ('plex', 'jellyfin', 'emby', 'subsonic', 'kodi', 'silo', 'plugin')),
    url             TEXT NOT NULL,
    token_secret_id INTEGER,
    enabled         INTEGER NOT NULL DEFAULT 1,
    on_import       INTEGER NOT NULL DEFAULT 1,
    on_rename       INTEGER NOT NULL DEFAULT 1,
    on_delete       INTEGER NOT NULL DEFAULT 1,
    path_from       TEXT NOT NULL DEFAULT '',
    path_to         TEXT NOT NULL DEFAULT '',
    allow_local_network INTEGER NOT NULL DEFAULT 1,
    last_ok_at      TEXT,
    last_error      TEXT NOT NULL DEFAULT '',
    web_url TEXT NOT NULL DEFAULT '',
    plain_password INTEGER NOT NULL DEFAULT 0
);

INSERT INTO media_servers_new(id, created_at, created_by, updated_at, updated_by, name, kind, url, token_secret_id,
    enabled, on_import, on_rename, on_delete, path_from, path_to, allow_local_network, last_ok_at, last_error, web_url, plain_password)
SELECT id, created_at, created_by, updated_at, updated_by, name, kind, url, token_secret_id,
    enabled, on_import, on_rename, on_delete, path_from, path_to, allow_local_network, last_ok_at, last_error, web_url, plain_password
FROM media_servers;

DROP TABLE media_servers;
ALTER TABLE media_servers_new RENAME TO media_servers;

CREATE TABLE user_links_new (
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider        TEXT NOT NULL CHECK (provider IN ('plex', 'jellyfin', 'emby', 'silo') OR provider GLOB 'plugin:[a-z0-9]*'),
    external_id     TEXT NOT NULL,
    external_name   TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    token_secret_id INTEGER,
    PRIMARY KEY (provider, external_id)
);

INSERT INTO user_links_new(user_id, provider, external_id, external_name, created_at, token_secret_id)
SELECT user_id, provider, external_id, external_name, created_at, token_secret_id
FROM user_links;

DROP TABLE user_links;
ALTER TABLE user_links_new RENAME TO user_links;
CREATE INDEX user_links_user ON user_links(user_id);
