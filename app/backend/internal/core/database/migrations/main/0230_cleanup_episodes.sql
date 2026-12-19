-- Clean-up rules for episodes: a rule picks a show's episodes instead of whole titles, and
-- the episodes it picked wait on the Leaving soon list in their own marks.
ALTER TABLE cleanup_rules ADD COLUMN applies_to TEXT NOT NULL DEFAULT 'titles' CHECK (applies_to IN ('titles', 'episodes'));

CREATE TABLE cleanup_episode_marks (
    item_id   INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
    title_id  INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    rule_id   INTEGER NOT NULL REFERENCES cleanup_rules(id) ON DELETE CASCADE,
    why       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(why)),
    bytes     INTEGER NOT NULL DEFAULT 0,
    marked_at TEXT NOT NULL,
    leaves_at TEXT NOT NULL
);
CREATE INDEX cleanup_episode_marks_rule ON cleanup_episode_marks(rule_id);
CREATE INDEX cleanup_episode_marks_title ON cleanup_episode_marks(title_id);
