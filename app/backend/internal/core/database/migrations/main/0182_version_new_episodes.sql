-- What a Version does with an episode the show lists later: NULL follows the episode and its season, as before; 'want' wants it in this Version, 'skip' leaves it out of this Version.
ALTER TABLE versions ADD COLUMN new_episodes TEXT CHECK (new_episodes IN ('want', 'skip'));
