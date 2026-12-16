-- Each person's theme pick (JSON: theme id, light/dark/system, accent, colour-blind status colours); empty follows the server default.
ALTER TABLE user_profiles ADD COLUMN theme TEXT NOT NULL DEFAULT '';

-- Themes people made or imported, checked before they are kept.
CREATE TABLE user_themes (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    json       TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX user_themes_user_id ON user_themes(user_id);
