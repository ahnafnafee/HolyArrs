-- Keep this series complete (#1203): a movie series marked here gets its
-- newly released movies added by the daily movie refresh, as Radarr does
-- for a monitored collection. Off for every series to start with.
ALTER TABLE movie_collections ADD COLUMN keep_complete INTEGER NOT NULL DEFAULT 0;
