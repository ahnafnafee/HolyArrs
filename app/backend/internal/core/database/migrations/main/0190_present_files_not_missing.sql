-- A search that found nothing put a Slot back to wanted (Missing) when its
-- file was present but its quality could not be read (#1744). A Slot with a
-- present file looks for a better copy instead, as everywhere else.
UPDATE slots SET state = 'better_wanted', last_reason = 'its file is present: looking for a better copy',
    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), updated_by = '{"kind":"system"}'
WHERE state = 'wanted' AND file_id IN (SELECT id FROM files WHERE state = 'present');
