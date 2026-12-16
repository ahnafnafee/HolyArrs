-- The Library folder new titles on a Pick rules go to (#1961), one per kind.
CREATE TABLE pick_rules_folders (
	pick_rules_id INTEGER NOT NULL REFERENCES pick_rules(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	library_folder_id INTEGER NOT NULL REFERENCES library_folders(id) ON DELETE CASCADE,
	PRIMARY KEY (pick_rules_id, kind)
);
CREATE INDEX pick_rules_folders_library_folder_id ON pick_rules_folders(library_folder_id);
