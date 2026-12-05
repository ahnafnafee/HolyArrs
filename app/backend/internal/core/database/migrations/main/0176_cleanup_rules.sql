-- Clean-up rules: saved rules that pick titles to leave the Library, the titles they picked
-- (the Leaving soon list), a Keep mark on titles no rule may pick, and the daily run.
CREATE TABLE cleanup_rules (
    id                INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name              TEXT NOT NULL,
    kind              TEXT NOT NULL CHECK (kind IN ('movie', 'show')),
    library_folder_id INTEGER REFERENCES library_folders(id) ON DELETE CASCADE,
    conditions        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(conditions)),
    grace_days        INTEGER NOT NULL DEFAULT 14 CHECK (grace_days BETWEEN 0 AND 365),
    never_add         INTEGER NOT NULL DEFAULT 0 CHECK (never_add IN (0, 1)),
    plex_label        INTEGER NOT NULL DEFAULT 0 CHECK (plex_label IN (0, 1)),
    state             TEXT NOT NULL DEFAULT 'preview' CHECK (state IN ('preview', 'on', 'off')),
    previewed_at      TEXT
);
CREATE INDEX cleanup_rules_folder ON cleanup_rules(library_folder_id);

CREATE TABLE cleanup_marks (
    title_id  INTEGER PRIMARY KEY REFERENCES titles(id) ON DELETE CASCADE,
    rule_id   INTEGER NOT NULL REFERENCES cleanup_rules(id) ON DELETE CASCADE,
    why       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(why)),
    bytes     INTEGER NOT NULL DEFAULT 0,
    marked_at TEXT NOT NULL,
    leaves_at TEXT NOT NULL
);
CREATE INDEX cleanup_marks_rule ON cleanup_marks(rule_id);

ALTER TABLE titles ADD COLUMN keep INTEGER NOT NULL DEFAULT 0 CHECK (keep IN (0, 1));

INSERT INTO schedules (created_at, created_by, updated_at, updated_by, kind, every_seconds, enabled) VALUES
    (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{"kind":"system"}', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), '{"kind":"system"}', 'cleanup_rules', 86400, 1)
ON CONFLICT (kind) DO NOTHING;
