-- Simkl (#1469): each person may sign in with Simkl, with the owner's own
-- Simkl app, to read their Simkl lists (Outside lists of kind simkl_list)
-- and, when they turn on "Bring in what I watch elsewhere", what they
-- watched there as their own Watched marks.
--
-- simkl_people is one person's sign-in: tokens_secret is the vault secret
-- with the access and refresh tokens; seen keeps, per list or watched
-- read, Simkl's activities stamp when it was last read whole, so a read
-- asks Simkl only after something changed.
CREATE TABLE simkl_people (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    tokens_secret INTEGER,
    expires_at    TEXT NOT NULL DEFAULT '',
    history_on    INTEGER NOT NULL DEFAULT 0,
    problem       TEXT NOT NULL DEFAULT '',
    seen          TEXT NOT NULL DEFAULT '{}',
    updated_at    TEXT NOT NULL
);

-- simkl_watch_state holds what a person watched on Simkl for the Library
-- titles; it counts only in that person's own Watched marks. Movies keep
-- season and episode at 0.
CREATE TABLE simkl_watch_state (
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title_id        INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('movie', 'episode')),
    season          INTEGER NOT NULL DEFAULT 0,
    episode         INTEGER NOT NULL DEFAULT 0,
    last_watched_at TEXT,
    read_at         TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id, season, episode)
);
CREATE INDEX simkl_watch_state_title ON simkl_watch_state(title_id);

-- Outside lists get a fourth kind, simkl_list: one status of the saver's
-- Simkl list (watching, plantowatch, hold, completed or dropped). SQLite
-- cannot change a CHECK, so the table is copied. No table points at
-- outside_lists.
CREATE TABLE outside_lists_new (
    id                INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name              TEXT NOT NULL UNIQUE COLLATE NOCASE,
    kind              TEXT NOT NULL CHECK (kind IN ('tmdb_list', 'trakt_list', 'mdblist_list', 'simkl_list')),
    ref               TEXT NOT NULL,
    library_folder_id INTEGER NOT NULL REFERENCES library_folders(id),
    pick_rules_id     INTEGER REFERENCES pick_rules(id),
    keep_up_to_date   INTEGER NOT NULL DEFAULT 1,
    search_on_add     INTEGER NOT NULL DEFAULT 0,
    release_gate      TEXT NOT NULL DEFAULT '',
    enabled           INTEGER NOT NULL DEFAULT 1,
    sync_every_hours  INTEGER NOT NULL DEFAULT 12 CHECK (sync_every_hours BETWEEN 6 AND 168),
    last_synced_at    TEXT,
    last_result       TEXT NOT NULL DEFAULT '',
    last_error        TEXT NOT NULL DEFAULT '',
    title_kind        TEXT NOT NULL DEFAULT 'movie' CHECK (title_kind IN ('movie', 'show')),
    seasons           TEXT NOT NULL DEFAULT '',
    new_seasons       TEXT NOT NULL DEFAULT ''
);
INSERT INTO outside_lists_new (id, created_at, created_by, updated_at, updated_by, name, kind, ref, library_folder_id, pick_rules_id,
    keep_up_to_date, search_on_add, release_gate, enabled, sync_every_hours, last_synced_at, last_result, last_error, title_kind, seasons, new_seasons)
SELECT id, created_at, created_by, updated_at, updated_by, name, kind, ref, library_folder_id, pick_rules_id,
    keep_up_to_date, search_on_add, release_gate, enabled, sync_every_hours, last_synced_at, last_result, last_error, title_kind, seasons, new_seasons FROM outside_lists;
DROP TABLE outside_lists;
ALTER TABLE outside_lists_new RENAME TO outside_lists;
