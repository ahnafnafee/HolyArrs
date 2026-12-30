-- A subdl subtitle is known by its number alone. Rows saved with the rest of
-- the link behind the number get the same short id a search gives now, so a
-- saved or turned-down subtitle is still recognised. Where a file holds the
-- same turned-down subtitle twice, one row stays.
UPDATE subtitles
SET site_key = rtrim(replace(substr(site_key, 1, instr(site_key, '?')), '.zip?', '?'), '?')
WHERE site_key LIKE '_%?%api_key=%';

UPDATE OR REPLACE subtitle_turned_down
SET site_key = rtrim(replace(substr(site_key, 1, instr(site_key, '?')), '.zip?', '?'), '?')
WHERE site_key LIKE '_%?%api_key=%';

-- The same for a save that was cut off and is finished at the next look.
UPDATE subtitle_saves
SET row = json_set(row, '$.site_key', rtrim(replace(substr(json_extract(row, '$.site_key'), 1,
    instr(json_extract(row, '$.site_key'), '?')), '.zip?', '?'), '?'))
WHERE CASE WHEN json_valid(row) THEN json_extract(row, '$.site_key') LIKE '_%?%api_key=%' ELSE 0 END;

-- The same for translations asked for earlier, waiting or finished.
UPDATE jobs
SET params = json_set(params, '$.site_key', rtrim(replace(substr(json_extract(params, '$.site_key'), 1,
    instr(json_extract(params, '$.site_key'), '?')), '.zip?', '?'), '?'))
WHERE kind = 'subtitle_translate' AND params LIKE '%api_key=%'
  AND CASE WHEN json_valid(params) THEN json_extract(params, '$.site_key') LIKE '_%?%api_key=%' ELSE 0 END;

UPDATE jobs
SET params = json_set(params, '$.site_link', rtrim(substr(json_extract(params, '$.site_link'), 1,
    instr(json_extract(params, '$.site_link'), '?')), '?'))
WHERE kind = 'subtitle_translate' AND params LIKE '%api_key=%'
  AND CASE WHEN json_valid(params) THEN json_extract(params, '$.site_link') LIKE '_%?%api_key=%' ELSE 0 END;
