-- A removal from the Downloader that failed waits for its next try
-- (removal_retry_at), longer after each failed try (removal_tries). One the
-- Downloader refuses outright is not tried again on its own: removal_refused
-- holds its words until the person picks what to do. Add-only.
ALTER TABLE downloads ADD COLUMN removal_retry_at TEXT;
ALTER TABLE downloads ADD COLUMN removal_tries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN removal_refused TEXT NOT NULL DEFAULT '';
