-- Active, finished, and case-insensitive external-id Download lookups scan
-- every Download of a Downloader (or the whole table) once history grows;
-- partial and expression indexes keep them to the matching rows.
CREATE INDEX downloads_downloader_active ON downloads(downloader_id, state, id)
    WHERE state IN ('sent', 'queued', 'downloading', 'stalled', 'paused');
CREATE INDEX downloads_downloader_finished ON downloads(downloader_id, id)
    WHERE state = 'finished';
CREATE INDEX downloads_downloader_lower_external_id ON downloads(downloader_id, lower(external_id));
