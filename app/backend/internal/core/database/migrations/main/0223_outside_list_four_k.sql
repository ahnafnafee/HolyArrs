-- Each Outside list may say for itself whether what it adds also keeps a 4K
-- copy: empty follows the Movies and TV defaults, on or off. A folder or
-- Pick rules id of 0 takes the defaults'.
ALTER TABLE outside_lists ADD COLUMN four_k TEXT NOT NULL DEFAULT '' CHECK (four_k IN ('', 'on', 'off'));
ALTER TABLE outside_lists ADD COLUMN four_k_library_folder_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE outside_lists ADD COLUMN four_k_pick_rules_id INTEGER NOT NULL DEFAULT 0;
