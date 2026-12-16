-- A user may give a movie or show their own title (#794). name stays the
-- title shown everywhere; custom_name is the user's own title (NULL: none,
-- name follows the metadata source); provider_name keeps the source's name,
-- which releases, searches and other apps still use while custom_name is set.
ALTER TABLE titles ADD COLUMN provider_name TEXT;
ALTER TABLE titles ADD COLUMN custom_name TEXT;
UPDATE titles SET provider_name = name;

-- Search finds a title under its own title by the source's name too.
DROP TRIGGER title_search_update;

CREATE TRIGGER title_search_update AFTER UPDATE OF id, name, sort_name, aliases, year, original_name, provider_name, custom_name ON titles
WHEN old.id IS NOT new.id OR old.name IS NOT new.name OR old.sort_name IS NOT new.sort_name
    OR old.aliases IS NOT new.aliases OR old.year IS NOT new.year OR old.original_name IS NOT new.original_name
    OR ((old.custom_name IS NOT NULL OR new.custom_name IS NOT NULL) AND (old.custom_name IS NOT new.custom_name OR old.provider_name IS NOT new.provider_name))
BEGIN
    UPDATE title_search SET rowid = new.id, name = new.name, sort_name = new.sort_name,
        aliases = trim(coalesce(new.original_name, '') || ' '
            || CASE WHEN new.custom_name IS NOT NULL THEN coalesce(new.provider_name, '') || ' ' ELSE '' END
            || coalesce((SELECT group_concat(value, ' ') FROM json_each(new.aliases)), '')), year = new.year
    WHERE rowid = old.id;
END;
