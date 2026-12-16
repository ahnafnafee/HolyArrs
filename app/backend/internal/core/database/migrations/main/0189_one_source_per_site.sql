-- Prowlarr sends each site once per app, and each app made its own Source:
-- "Site (Prowlarr)" and "Site (Prowlarr) (movies)". Fold them into one that
-- serves every kind (#1748). A Source now keeps each app's entry under
-- old_app_<app>. A folded app keeps the id it knows under old_app_id_<app>,
-- and the ids folded away stay under old_app_merged for History. A pair a
-- person set up differently (one paused by hand, other priority, use, least
-- seeders, tags, Downloader, proxy, languages or limits) is left as two.

UPDATE sources SET extra = json_remove(json_set(extra, '$.old_app_' || json_extract(extra, '$.old_app'),
        json_extract(extra, '$.old_app_indexer')), '$.old_app_indexer')
WHERE json_extract(extra, '$.old_app') IN ('sonarr', 'radarr', 'lidarr') AND json_extract(extra, '$.old_app_indexer') IS NOT NULL;

CREATE TABLE source_merges (
    dup       INTEGER NOT NULL PRIMARY KEY,
    keep      INTEGER NOT NULL,
    side      TEXT NOT NULL,
    dup_name  TEXT NOT NULL,
    dup_given TEXT NOT NULL
);

INSERT INTO source_merges (dup, keep, side, dup_name, dup_given)
WITH sent AS (
    SELECT id, json_extract(extra, '$.old_app') AS side, url, format, protocol,
        lower(json_extract(json_extract(extra, '$.old_app_' || json_extract(extra, '$.old_app')), '$.name')) AS site
    FROM sources WHERE json_extract(extra, '$.old_app') IN ('sonarr', 'radarr', 'lidarr')
), one AS (
    -- Each app's oldest Source for the site.
    SELECT min(id) AS id, side, url, format, protocol, site FROM sent WHERE site IS NOT NULL
    GROUP BY url, format, protocol, site, side
), pairs AS (
    SELECT o.id AS dup, o.side AS side,
        (SELECT min(f.id) FROM one f WHERE f.url = o.url AND f.format = o.format AND f.protocol = o.protocol AND f.site = o.site) AS keep
    FROM one o
)
SELECT p.dup, p.keep, p.side, d.name, coalesce(json_extract(d.extra, '$.old_app_name'), '')
FROM pairs p JOIN sources d ON d.id = p.dup JOIN sources k ON k.id = p.keep
WHERE p.dup <> p.keep
    AND (d.state = 'disabled') = (k.state = 'disabled')
    AND d.priority = k.priority AND d.use_for = k.use_for AND d.min_seeders IS k.min_seeders
    AND d.tags = k.tags AND d.downloader_id IS k.downloader_id
    AND d.proxy_url = k.proxy_url AND d.proxy_allow_local_network = k.proxy_allow_local_network
    AND d.allow_local_network = k.allow_local_network
    AND d.multi_languages = k.multi_languages AND d.no_language_languages = k.no_language_languages
    AND json_remove(d.limits, '$.seed_goal') = json_remove(k.limits, '$.seed_goal');

-- The sonarr app's copies.
UPDATE sources SET
    kinds = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(sources.kinds) UNION SELECT value FROM json_each(d.kinds) ORDER BY 1)),
    categories = CASE WHEN json_extract(d.categories, '$.tv') IS NULL THEN sources.categories
        ELSE json_set(sources.categories, '$.tv', json(json_extract(d.categories, '$.tv'))) END,
    min_seeders = coalesce(sources.min_seeders, d.min_seeders),
    limits = CASE
        WHEN json_extract(sources.limits, '$.seed_goal') IS NULL AND json_extract(d.limits, '$.seed_goal') IS NOT NULL
            THEN json_set(sources.limits, '$.seed_goal', json(json_extract(d.limits, '$.seed_goal')))
        WHEN json_extract(d.limits, '$.seed_goal.pack_minutes') IS NOT NULL
            THEN json_set(sources.limits, '$.seed_goal.pack_minutes', json_extract(d.limits, '$.seed_goal.pack_minutes'))
        ELSE sources.limits END,
    -- A copy resting after failures keeps the Source resting until it ends.
    state = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN 'paused' ELSE sources.state END,
    pause_reason = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.pause_reason ELSE sources.pause_reason END,
    paused_until = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.paused_until
        WHEN sources.state = 'paused' AND d.state = 'paused' THEN max(coalesce(sources.paused_until, ''), coalesce(d.paused_until, '')) ELSE sources.paused_until END,
    secret_ref = coalesce(sources.secret_ref, d.secret_ref),
    path_secret_ref = coalesce(sources.path_secret_ref, d.path_secret_ref),
    proxy_secret_ref = coalesce(sources.proxy_secret_ref, d.proxy_secret_ref),
    extra = json_set(sources.extra,
        '$.old_app_sonarr', json_extract(d.extra, '$.old_app_sonarr'),
        '$.old_app_id_sonarr', CAST(d.id AS TEXT),
        '$.old_app_merged', ltrim(coalesce(json_extract(sources.extra, '$.old_app_merged'), '') || ',' || d.id, ','))
FROM source_merges m JOIN sources d ON d.id = m.dup
WHERE sources.id = m.keep AND m.side = 'sonarr';

-- The radarr app's copies.
UPDATE sources SET
    kinds = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(sources.kinds) UNION SELECT value FROM json_each(d.kinds) ORDER BY 1)),
    categories = CASE WHEN json_extract(d.categories, '$.movie') IS NULL THEN sources.categories
        ELSE json_set(sources.categories, '$.movie', json(json_extract(d.categories, '$.movie'))) END,
    min_seeders = coalesce(sources.min_seeders, d.min_seeders),
    limits = CASE
        WHEN json_extract(sources.limits, '$.seed_goal') IS NULL AND json_extract(d.limits, '$.seed_goal') IS NOT NULL
            THEN json_set(sources.limits, '$.seed_goal', json(json_extract(d.limits, '$.seed_goal')))
        ELSE sources.limits END,
    -- A copy resting after failures keeps the Source resting until it ends.
    state = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN 'paused' ELSE sources.state END,
    pause_reason = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.pause_reason ELSE sources.pause_reason END,
    paused_until = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.paused_until
        WHEN sources.state = 'paused' AND d.state = 'paused' THEN max(coalesce(sources.paused_until, ''), coalesce(d.paused_until, '')) ELSE sources.paused_until END,
    secret_ref = coalesce(sources.secret_ref, d.secret_ref),
    path_secret_ref = coalesce(sources.path_secret_ref, d.path_secret_ref),
    proxy_secret_ref = coalesce(sources.proxy_secret_ref, d.proxy_secret_ref),
    extra = json_set(sources.extra,
        '$.old_app_radarr', json_extract(d.extra, '$.old_app_radarr'),
        '$.old_app_id_radarr', CAST(d.id AS TEXT),
        '$.old_app_merged', ltrim(coalesce(json_extract(sources.extra, '$.old_app_merged'), '') || ',' || d.id, ','))
FROM source_merges m JOIN sources d ON d.id = m.dup
WHERE sources.id = m.keep AND m.side = 'radarr';

-- The lidarr app's copies.
UPDATE sources SET
    kinds = (SELECT json_group_array(value) FROM (SELECT value FROM json_each(sources.kinds) UNION SELECT value FROM json_each(d.kinds) ORDER BY 1)),
    categories = CASE WHEN json_extract(d.categories, '$.music') IS NULL THEN sources.categories
        ELSE json_set(sources.categories, '$.music', json(json_extract(d.categories, '$.music'))) END,
    min_seeders = coalesce(sources.min_seeders, d.min_seeders),
    limits = CASE
        WHEN json_extract(sources.limits, '$.seed_goal') IS NULL AND json_extract(d.limits, '$.seed_goal') IS NOT NULL
            THEN json_set(sources.limits, '$.seed_goal', json(json_extract(d.limits, '$.seed_goal')))
        ELSE sources.limits END,
    -- A copy resting after failures keeps the Source resting until it ends.
    state = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN 'paused' ELSE sources.state END,
    pause_reason = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.pause_reason ELSE sources.pause_reason END,
    paused_until = CASE WHEN sources.state = 'enabled' AND d.state = 'paused' THEN d.paused_until
        WHEN sources.state = 'paused' AND d.state = 'paused' THEN max(coalesce(sources.paused_until, ''), coalesce(d.paused_until, '')) ELSE sources.paused_until END,
    secret_ref = coalesce(sources.secret_ref, d.secret_ref),
    path_secret_ref = coalesce(sources.path_secret_ref, d.path_secret_ref),
    proxy_secret_ref = coalesce(sources.proxy_secret_ref, d.proxy_secret_ref),
    extra = json_set(sources.extra,
        '$.old_app_lidarr', json_extract(d.extra, '$.old_app_lidarr'),
        '$.old_app_id_lidarr', CAST(d.id AS TEXT),
        '$.old_app_merged', ltrim(coalesce(json_extract(sources.extra, '$.old_app_merged'), '') || ',' || d.id, ','))
FROM source_merges m JOIN sources d ON d.id = m.dup
WHERE sources.id = m.keep AND m.side = 'lidarr';

UPDATE releases SET source_id = (SELECT keep FROM source_merges WHERE dup = releases.source_id) WHERE source_id IN (SELECT dup FROM source_merges);
UPDATE source_calls SET source_id = (SELECT keep FROM source_merges WHERE dup = source_calls.source_id) WHERE source_id IN (SELECT dup FROM source_merges);

DELETE FROM secrets WHERE id IN (
    SELECT secret_ref FROM sources WHERE id IN (SELECT dup FROM source_merges)
    UNION SELECT proxy_secret_ref FROM sources WHERE id IN (SELECT dup FROM source_merges)
    UNION SELECT path_secret_ref FROM sources WHERE id IN (SELECT dup FROM source_merges))
    AND id NOT IN (
    SELECT secret_ref FROM sources WHERE secret_ref IS NOT NULL AND id NOT IN (SELECT dup FROM source_merges)
    UNION SELECT proxy_secret_ref FROM sources WHERE proxy_secret_ref IS NOT NULL AND id NOT IN (SELECT dup FROM source_merges)
    UNION SELECT path_secret_ref FROM sources WHERE path_secret_ref IS NOT NULL AND id NOT IN (SELECT dup FROM source_merges));

DELETE FROM sources WHERE id IN (SELECT dup FROM source_merges);

UPDATE sources SET name = m.dup_name, extra = json_set(sources.extra, '$.old_app_name', m.dup_given)
FROM source_merges m
WHERE sources.id = m.keep AND m.side = 'sonarr' AND sources.name = json_extract(sources.extra, '$.old_app_name')
    AND (m.dup_name <> m.dup_given OR (sources.name LIKE '% (shows)' OR sources.name LIKE '% (movies)' OR sources.name LIKE '% (music)') AND NOT (m.dup_name LIKE '% (shows)' OR m.dup_name LIKE '% (movies)' OR m.dup_name LIKE '% (music)'));

UPDATE sources SET name = m.dup_name, extra = json_set(sources.extra, '$.old_app_name', m.dup_given)
FROM source_merges m
WHERE sources.id = m.keep AND m.side = 'radarr' AND sources.name = json_extract(sources.extra, '$.old_app_name')
    AND (m.dup_name <> m.dup_given OR (sources.name LIKE '% (shows)' OR sources.name LIKE '% (movies)' OR sources.name LIKE '% (music)') AND NOT (m.dup_name LIKE '% (shows)' OR m.dup_name LIKE '% (movies)' OR m.dup_name LIKE '% (music)'));

UPDATE sources SET name = m.dup_name, extra = json_set(sources.extra, '$.old_app_name', m.dup_given)
FROM source_merges m
WHERE sources.id = m.keep AND m.side = 'lidarr' AND sources.name = json_extract(sources.extra, '$.old_app_name')
    AND (m.dup_name <> m.dup_given OR (sources.name LIKE '% (shows)' OR sources.name LIKE '% (movies)' OR sources.name LIKE '% (music)') AND NOT (m.dup_name LIKE '% (shows)' OR m.dup_name LIKE '% (movies)' OR m.dup_name LIKE '% (music)'));

DROP TABLE source_merges;
