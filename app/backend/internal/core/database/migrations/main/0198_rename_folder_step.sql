-- holyarrs:foreign-key-rebuild
-- Rename files can also rename a show's folder: one more step kind, the
-- folder itself, journalled with the files so a cut-off run finishes it.
CREATE TABLE rename_steps_new (
    id         INTEGER PRIMARY KEY,
    created_at TEXT NOT NULL,
    job_id     INTEGER,
    file_id    INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    from_path  TEXT NOT NULL,
    to_path    TEXT NOT NULL,
    to_rel     TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('pending', 'done', 'failed')),
    error      TEXT,
    part       TEXT NOT NULL DEFAULT 'video' CHECK (part IN ('video', 'subtitle', 'folder'))
);
INSERT INTO rename_steps_new (id, created_at, job_id, file_id, from_path, to_path, to_rel, state, error, part)
    SELECT id, created_at, job_id, file_id, from_path, to_path, to_rel, state, error, part FROM rename_steps;
DROP TABLE rename_steps;
ALTER TABLE rename_steps_new RENAME TO rename_steps;
CREATE INDEX rename_steps_pending ON rename_steps(state) WHERE state = 'pending';
CREATE INDEX rename_steps_file ON rename_steps(file_id);
