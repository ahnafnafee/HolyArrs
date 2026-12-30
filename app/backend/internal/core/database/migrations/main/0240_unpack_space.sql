CREATE TABLE download_space_pauses (
    download_id INTEGER PRIMARY KEY REFERENCES downloads(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL,
    paused_at TEXT NOT NULL
);

CREATE TRIGGER download_space_pause_end
AFTER UPDATE OF state, external_id ON downloads
WHEN NEW.external_id <> OLD.external_id OR NEW.state NOT IN ('sent','queued','downloading','stalled','paused')
BEGIN
    DELETE FROM download_space_pauses WHERE download_id = OLD.id;
END;
