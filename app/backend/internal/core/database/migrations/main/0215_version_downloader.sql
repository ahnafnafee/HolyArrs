-- A Version may choose its own Downloader and category. No foreign key:
-- removing that Downloader leaves the Version on automatic routing again.
ALTER TABLE versions ADD COLUMN downloader_id INTEGER;
ALTER TABLE versions ADD COLUMN category TEXT NOT NULL DEFAULT '';

-- The category each Download was sent with.
ALTER TABLE downloads ADD COLUMN category TEXT NOT NULL DEFAULT '';

-- The Version categories each Downloader watches: those its Versions use now
-- (pinned to it, or on automatic) and those our Downloads in it still hold.
-- A name nothing uses any more is dropped, so another app's category typed
-- by mistake is not watched for good.
ALTER TABLE downloaders ADD COLUMN version_categories TEXT NOT NULL DEFAULT '[]';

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
