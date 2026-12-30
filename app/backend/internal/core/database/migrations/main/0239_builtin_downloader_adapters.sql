-- holyarrs:foreign-key-rebuild
-- Allow the four HolyArrs Built-in downloader adapters while keeping
-- Downloader identities, dependent rows, triggers and every later column.
-- Existing rows are copied unchanged.

DROP TRIGGER import_created_downloader_resumed;
DROP TRIGGER import_created_downloader_gone;
DROP TRIGGER version_category_added;
DROP TRIGGER version_category_changed;
DROP TRIGGER version_category_removed;
DROP TRIGGER downloader_version_categories;
DROP TRIGGER download_category_added;
DROP TRIGGER download_category_changed;
DROP TRIGGER download_category_removed;

CREATE TABLE downloaders_new (
    id           INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name         TEXT NOT NULL UNIQUE,
    adapter      TEXT NOT NULL CHECK (adapter IN ('qbittorrent', 'sabnzbd', 'transmission', 'nzbget', 'deluge', 'rtorrent', 'aria2', 'plugin-torrent', 'plugin-usenet', 'plugin', 'holyarrs-torrent', 'holyarrs-usenet', 'holyarrs-soulseek', 'holyarrs-direct')),
    protocol     TEXT NOT NULL CHECK (protocol IN ('torrent', 'usenet') OR (length(protocol) BETWEEN 2 AND 31 AND protocol GLOB '[a-z]*' AND protocol NOT GLOB '*[^a-z0-9-]*')),
    url          TEXT NOT NULL,
    secret_ref   INTEGER,
    category     TEXT NOT NULL DEFAULT 'holyarrs',
    priority     INTEGER NOT NULL DEFAULT 1,
    path_map     TEXT NOT NULL DEFAULT '[]',
    after_import TEXT NOT NULL DEFAULT 'leave' CHECK (after_import IN ('leave', 'remove', 'recategorize')),
    seed_goal    TEXT NOT NULL DEFAULT '{}',
    state        TEXT NOT NULL DEFAULT 'ok' CHECK (state IN ('ok', 'unreachable', 'auth_failed', 'disabled')),
    username     TEXT NOT NULL DEFAULT '',
    allow_local_network INTEGER NOT NULL DEFAULT 0,
    backoff_until TEXT,
    fail_count   INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    checked_at   TEXT,
    removed      INTEGER NOT NULL DEFAULT 0,
    writable     INTEGER NOT NULL DEFAULT 1,
    clear_finished INTEGER NOT NULL DEFAULT 1,
    tags         TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tags)),
    category_movies TEXT NOT NULL DEFAULT '',
    category_shows  TEXT NOT NULL DEFAULT '',
    category_music  TEXT NOT NULL DEFAULT '',
    category_after_import TEXT NOT NULL DEFAULT '',
    own_only     INTEGER NOT NULL DEFAULT 0,
    categories_imported TEXT NOT NULL DEFAULT '[]',
    after_import_per_type INTEGER NOT NULL DEFAULT 0,
    category_after_import_movies TEXT NOT NULL DEFAULT '',
    category_after_import_shows TEXT NOT NULL DEFAULT '',
    category_after_import_music TEXT NOT NULL DEFAULT '',
    category_after_replace TEXT NOT NULL DEFAULT '',
    version_categories TEXT NOT NULL DEFAULT '[]'
);

INSERT INTO downloaders_new(id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url,
    secret_ref, category, priority, path_map, after_import, seed_goal, state, username, allow_local_network,
    backoff_until, fail_count, last_error, checked_at, removed, writable, clear_finished, tags,
    category_movies, category_shows, category_music, category_after_import, own_only, categories_imported,
    after_import_per_type, category_after_import_movies, category_after_import_shows,
    category_after_import_music, category_after_replace, version_categories)
SELECT id, created_at, created_by, updated_at, updated_by, name, adapter, protocol, url,
    secret_ref, category, priority, path_map, after_import, seed_goal, state, username, allow_local_network,
    backoff_until, fail_count, last_error, checked_at, removed, writable, clear_finished, tags,
    category_movies, category_shows, category_music, category_after_import, own_only, categories_imported,
    after_import_per_type, category_after_import_movies, category_after_import_shows,
    category_after_import_music, category_after_replace, version_categories FROM downloaders;

DROP TABLE downloaders;
ALTER TABLE downloaders_new RENAME TO downloaders;

CREATE TRIGGER import_created_downloader_resumed AFTER UPDATE OF state ON downloaders
WHEN OLD.state = 'disabled' AND NEW.state <> 'disabled'
BEGIN
    UPDATE import_created SET live = 0 WHERE tbl = 'downloaders' AND item_id = NEW.id;
END;

CREATE TRIGGER import_created_downloader_gone AFTER DELETE ON downloaders
BEGIN
    UPDATE import_created SET live = 0 WHERE tbl = 'downloaders' AND item_id = OLD.id;
END;

CREATE TRIGGER version_category_added AFTER INSERT ON versions WHEN NEW.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]');
END;

CREATE TRIGGER version_category_changed AFTER UPDATE OF category, downloader_id ON versions
WHEN OLD.category <> '' OR NEW.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]');
END;

CREATE TRIGGER version_category_removed AFTER DELETE ON versions WHEN OLD.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]');
END;

CREATE TRIGGER downloader_version_categories AFTER INSERT ON downloaders
WHEN EXISTS (SELECT 1 FROM versions WHERE category <> '') BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]')
    WHERE id = NEW.id;
END;

CREATE TRIGGER download_category_added AFTER INSERT ON downloads WHEN NEW.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]')
    WHERE id = NEW.downloader_id;
END;

CREATE TRIGGER download_category_changed AFTER UPDATE OF state, category ON downloads
WHEN OLD.category <> '' OR NEW.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]')
    WHERE id IN (OLD.downloader_id, NEW.downloader_id);
END;

CREATE TRIGGER download_category_removed AFTER DELETE ON downloads WHEN OLD.category <> '' BEGIN
    UPDATE downloaders SET version_categories = COALESCE((SELECT json_group_array(c) FROM (
        SELECT category AS c FROM versions WHERE category <> '' AND (downloader_id IS NULL OR downloader_id = downloaders.id)
        UNION SELECT category FROM downloads WHERE downloader_id = downloaders.id AND category <> '' AND state NOT IN ('failed', 'vanished', 'cleaned'))), '[]')
    WHERE id = OLD.downloader_id;
END;
