-- Library access per person (#1346): the parts (movies, shows, music) a
-- person, or the people an invite link makes, never see. Empty keeps
-- everything, as before.
ALTER TABLE users ADD COLUMN hidden_parts TEXT NOT NULL DEFAULT '[]';
ALTER TABLE invites ADD COLUMN hidden_parts TEXT NOT NULL DEFAULT '[]';
