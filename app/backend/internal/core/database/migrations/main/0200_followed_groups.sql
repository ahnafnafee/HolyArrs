-- Followed release groups (#1623): the feed check notes each new Release
-- from a followed group in what it already reads. Links keep the Source's
-- key hidden, as stored Releases do.
CREATE TABLE followed_groups (
    id            INTEGER PRIMARY KEY,
    name          TEXT NOT NULL COLLATE NOCASE UNIQUE,
    auto_download INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL
);
CREATE TABLE group_releases (
    id           INTEGER PRIMARY KEY,
    group_id     INTEGER NOT NULL REFERENCES followed_groups(id) ON DELETE CASCADE,
    source_id    INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    link_ref     TEXT NOT NULL,
    protocol     TEXT NOT NULL,
    size         INTEGER NOT NULL DEFAULT 0,
    seeders      INTEGER,
    info_hash    TEXT NOT NULL DEFAULT '',
    published_at TEXT,
    seen_at      TEXT NOT NULL,
    kind         TEXT NOT NULL DEFAULT '',
    title_id     INTEGER REFERENCES titles(id) ON DELETE SET NULL,
    sent_at      TEXT,
    UNIQUE (source_id, name)
);
CREATE INDEX group_releases_group ON group_releases(group_id, seen_at);
CREATE INDEX group_releases_title ON group_releases(title_id) WHERE title_id IS NOT NULL;
CREATE INDEX group_releases_seen ON group_releases(seen_at);
