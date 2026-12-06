-- holyarrs:foreign-key-rebuild
-- Widen the linked account provider check to add Silo, keeping every link
-- and its stored token as they were.

CREATE TABLE user_links_new (
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider        TEXT NOT NULL CHECK (provider IN ('plex', 'jellyfin', 'emby', 'silo')),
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
