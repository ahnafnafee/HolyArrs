-- A trait an old app brought and the user renamed keeps that name when the
-- app sends it again.
ALTER TABLE own_traits ADD COLUMN renamed INTEGER NOT NULL DEFAULT 0;
