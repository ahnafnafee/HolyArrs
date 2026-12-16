-- The library a play came from, as the media server names it: Plex says it in
-- every session, Jellyfin and Emby through the playing item's ancestors.
ALTER TABLE plex_playbacks ADD COLUMN library TEXT NOT NULL DEFAULT '';
