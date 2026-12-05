-- Keep a person's album choices across metadata refreshes: a removal, and an include
-- past the artist's album kinds and release statuses.
ALTER TABLE parts ADD COLUMN user_removed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE parts ADD COLUMN user_included INTEGER NOT NULL DEFAULT 0;
