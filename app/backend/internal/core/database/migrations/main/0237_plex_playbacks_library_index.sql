-- Playback filters by library: covers the library list and ranking, and keeps
-- the newest-first History order when a library is picked.
CREATE INDEX plex_playbacks_library ON plex_playbacks(media_server_id, library, started_at DESC, id DESC, ended_at, watch_ms);
