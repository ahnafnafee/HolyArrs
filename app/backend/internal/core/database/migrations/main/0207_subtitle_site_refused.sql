-- holyarrs:foreign-key-rebuild
-- A Subtitle site may rest because it turned calls away for now (refused),
-- which is not the same as refusing the account details. pause_said keeps the
-- site's own short answer to the call that paused it, so the site page can
-- show what the site said. Every site row and its id are kept.

CREATE TABLE subtitle_sites_new (
    id                  INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name                TEXT NOT NULL UNIQUE,
    kind                TEXT NOT NULL,
    url                 TEXT NOT NULL,
    secret_ref          INTEGER,
    state               TEXT NOT NULL DEFAULT 'enabled' CHECK (state IN ('enabled', 'paused', 'disabled')),
    pause_reason        TEXT CHECK (pause_reason IN ('down', 'rate_limited', 'download_limit', 'login_refused', 'blocked', 'unreadable', 'refused')),
    paused_until        TEXT,
    failures            INTEGER NOT NULL DEFAULT 0,
    limits              TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(limits)),
    downloads_today     INTEGER NOT NULL DEFAULT 0,
    downloads_reset_at  TEXT,
    allow_local_network INTEGER NOT NULL DEFAULT 0,
    priority            INTEGER NOT NULL DEFAULT 25,
    machine_made        INTEGER NOT NULL DEFAULT 0,
    pause_said          TEXT
);

INSERT INTO subtitle_sites_new(id, created_at, created_by, updated_at, updated_by, name, kind, url, secret_ref, state,
    pause_reason, paused_until, failures, limits, downloads_today, downloads_reset_at, allow_local_network, priority, machine_made)
SELECT id, created_at, created_by, updated_at, updated_by, name, kind, url, secret_ref, state,
    pause_reason, paused_until, failures, limits, downloads_today, downloads_reset_at, allow_local_network, priority, machine_made
FROM subtitle_sites;

DROP TABLE subtitle_sites;
ALTER TABLE subtitle_sites_new RENAME TO subtitle_sites;
