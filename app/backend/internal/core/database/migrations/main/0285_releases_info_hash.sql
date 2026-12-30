-- A search asks which names a torrent's info hash was listed under before.
CREATE INDEX releases_info_hash ON releases(info_hash, name) WHERE info_hash IS NOT NULL;
