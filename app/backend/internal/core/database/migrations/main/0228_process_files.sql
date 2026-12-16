-- What a plugin changes in each new file of a Library folder after import
-- (held back): {"default_audio": "fr", "keep_audio": true}. Empty: nothing.
ALTER TABLE library_folders ADD COLUMN process_recipe TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(process_recipe));
-- The last change a plugin made to a file after import, or why it could not.
-- state: done (plugin made it), failed (reason says why; the file is as it was).
CREATE TABLE processed_files (
    file_id INTEGER PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
    state   TEXT NOT NULL CHECK (state IN ('done', 'failed')),
    plugin  TEXT NOT NULL DEFAULT '',
    reason  TEXT NOT NULL DEFAULT '',
    at      TEXT NOT NULL
);
