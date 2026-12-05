-- An invite can make the new person's Jellyfin or Emby account (#502):
-- media_server_id is the server (0 for none) and media_libraries the JSON
-- list of library ids the account may see, NULL for every library.
ALTER TABLE invites ADD COLUMN media_server_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invites ADD COLUMN media_libraries TEXT;
