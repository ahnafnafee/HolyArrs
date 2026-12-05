-- A qBittorrent Downloader may move a torrent to another category once every
-- Library file it gave was replaced by an upgrade (category_after_replace, ''
-- leaves it where it is). A Download records when it was moved
-- (replaced_moved_at), so it moves once. Add-only.
ALTER TABLE downloaders ADD COLUMN category_after_replace TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN replaced_moved_at TEXT;
