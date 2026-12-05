-- Issue #774: a title someone asks for can be added to their Plex watchlist.
-- Each person turns it on for themselves (off by default), once the owner
-- allows it in Request rules (the ask_plex_watchlist_add setting).
-- plex_watchlist_added keeps what HolyArrs itself put on a watchlist, so a
-- turned-down or taken-back ask removes only that and never a title the
-- person added by hand.
ALTER TABLE plex_watchlist_people ADD COLUMN add_requested INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS plex_watchlist_added (
    user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ask_id    INTEGER NOT NULL,
    plex_key  TEXT NOT NULL,
    added_at  TEXT NOT NULL,
    PRIMARY KEY (user_id, ask_id)
);
