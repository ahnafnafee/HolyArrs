-- Trakt for each person (#941): every person here may sign in with Trakt
-- on their own, and choose whether what they watch there counts as
-- watched for them. tokens_secret is the vault secret that holds the
-- access and refresh tokens. history_on says the person turned on
-- "Bring in what I watch elsewhere". problem keeps why Trakt ended the
-- sign-in, until the next one. The sign-in made before this (one for the
-- whole server) moves into the owner's row when the app first reads it,
-- with history_on set, so nothing changes for them. Create-only.
CREATE TABLE trakt_people (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    tokens_secret INTEGER,
    username      TEXT NOT NULL DEFAULT '',
    expires_at    TEXT NOT NULL DEFAULT '',
    history_on    INTEGER NOT NULL DEFAULT 0,
    problem       TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL
);
