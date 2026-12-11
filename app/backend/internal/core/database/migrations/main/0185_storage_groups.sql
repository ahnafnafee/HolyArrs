-- Storage groups: Library folders put together so a new title with no folder
-- of its own lands in the first group, by priority, that has room. Lower
-- priority numbers are tried first. folder_ids holds the member Library
-- folders (each in one group at most); last_picked holds the folder the round
-- robin picked last, by kind of title. No two groups share a priority, so the
-- order they are tried in is always plain.
CREATE TABLE storage_groups (
    id             INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    name           TEXT NOT NULL UNIQUE COLLATE NOCASE,
    priority       INTEGER NOT NULL UNIQUE CHECK (priority >= 1),
    strategy       TEXT NOT NULL DEFAULT 'most_free' CHECK (strategy IN ('manual', 'most_free', 'round_robin', 'most_free_percent')),
    min_free_space INTEGER NOT NULL DEFAULT 0 CHECK (min_free_space >= 0),
    enabled        INTEGER NOT NULL DEFAULT 1,
    folder_ids     TEXT NOT NULL DEFAULT '[]',
    last_picked    TEXT NOT NULL DEFAULT '{}'
);
