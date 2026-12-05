-- Movies and shows whose other names filled the old cap of 30 are fetched
-- again on the next refresh run, so the translations that never fit get in.
UPDATE titles SET refreshed_at = NULL
WHERE kind IN ('movie', 'show') AND json_array_length(aliases) >= 30;
