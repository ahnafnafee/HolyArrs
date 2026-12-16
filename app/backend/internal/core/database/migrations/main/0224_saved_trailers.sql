-- Trailers saved beside movies and shows: one row per title that was looked
-- at. state: saving, saved (HolyArrs wrote path), present (one was already
-- there), none (no trailer exists), failed.
CREATE TABLE saved_trailers (
    title_id  INTEGER PRIMARY KEY REFERENCES titles(id) ON DELETE CASCADE,
    state     TEXT NOT NULL CHECK (state IN ('saving', 'saved', 'present', 'none', 'failed')),
    path      TEXT NOT NULL DEFAULT '',
    video_key TEXT NOT NULL DEFAULT '',
    height    INTEGER NOT NULL DEFAULT 0,
    -- the written file's length: only a file that still matches is deleted
    size      INTEGER NOT NULL DEFAULT 0,
    tried_at  TEXT NOT NULL
);
