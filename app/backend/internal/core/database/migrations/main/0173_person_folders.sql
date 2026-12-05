-- One person's own Library folders for what they ask for: a movie, a show and
-- a music folder. NULL (every row so far) means the Request settings' folder,
-- as before. Not a foreign key: a folder that is gone is skipped when used.
ALTER TABLE user_ask_settings ADD COLUMN movie_folder_id INTEGER;
ALTER TABLE user_ask_settings ADD COLUMN show_folder_id INTEGER;
ALTER TABLE user_ask_settings ADD COLUMN music_folder_id INTEGER;
