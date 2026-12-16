-- An old copy moved to the holding folder for a replacement that was not
-- placed, and that could not be put back (#1849). The clean-up never deletes
-- it on its own, as it is often the only copy; Restore clears the mark.
ALTER TABLE files ADD COLUMN hold_unresolved INTEGER NOT NULL DEFAULT 0;
