-- Preserve existing choices while extending the column's CHECK constraint.
CREATE TEMP TABLE show_season_choices (id INTEGER PRIMARY KEY, season_choice TEXT);
INSERT INTO show_season_choices SELECT id, season_choice FROM titles;
ALTER TABLE titles DROP COLUMN season_choice;
ALTER TABLE titles ADD COLUMN season_choice TEXT
    CHECK (season_choice IS NULL OR season_choice IN ('all', 'future', 'latest', 'pilot', 'none'));
UPDATE titles SET season_choice = (SELECT season_choice FROM show_season_choices WHERE show_season_choices.id = titles.id);
DROP TABLE show_season_choices;
