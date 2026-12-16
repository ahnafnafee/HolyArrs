-- A show's own season folder choice: on, off, or '' to follow the naming setting.
ALTER TABLE titles ADD COLUMN season_folders TEXT NOT NULL DEFAULT '';
