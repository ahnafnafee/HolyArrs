-- The Library folder a request chose when it was made (#992), used when it
-- is approved unless the approver picks another. Empty: the usual folder.
ALTER TABLE asks ADD COLUMN library_folder_id INTEGER REFERENCES library_folders(id) ON DELETE SET NULL;
CREATE INDEX asks_library_folder_id ON asks(library_folder_id);
