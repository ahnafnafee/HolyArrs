-- An Outside list may make Requests instead of adding to the Library. What
-- it asked for is remembered, so a Request that was turned down, taken back
-- or removed is not made again at the next read.
ALTER TABLE outside_lists ADD COLUMN make_requests INTEGER NOT NULL DEFAULT 0;
CREATE TABLE outside_list_asks (
    list_id INTEGER NOT NULL REFERENCES outside_lists(id) ON DELETE CASCADE,
    entry_key TEXT NOT NULL,
    PRIMARY KEY (list_id, entry_key)
);
