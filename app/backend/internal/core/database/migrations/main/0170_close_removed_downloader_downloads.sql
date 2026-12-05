-- A failed or vanished download of a removed Downloader could not be ended by anyone: close those that were left open.
-- One that failed for dangerous files keeps its reason, so its Release stays blocked.
UPDATE downloads SET state = 'cleaned', cleaned_at = updated_at,
    state_reason = CASE WHEN state_reason LIKE 'dangerous files%' THEN state_reason ELSE 'the Downloader was removed' END
WHERE state IN ('failed', 'vanished') AND downloader_id IN (SELECT id FROM downloaders WHERE removed = 1);
