-- Show requests get their own approve-without-waiting permission,
-- auto_approve_shows (#1958); auto_approve now covers movies and music.
-- Everyone who had the one switch is given both, open invite links, the
-- saved New people list and the owner's own switch too, so nothing changes
-- on upgrade.
UPDATE users SET perms = json_insert(perms, '$[#]', 'auto_approve_shows')
WHERE json_valid(perms)
  AND EXISTS (SELECT 1 FROM json_each(users.perms) WHERE value = 'auto_approve')
  AND NOT EXISTS (SELECT 1 FROM json_each(users.perms) WHERE value = 'auto_approve_shows');

UPDATE invites SET perms = json_insert(perms, '$[#]', 'auto_approve_shows')
WHERE json_valid(perms)
  AND EXISTS (SELECT 1 FROM json_each(invites.perms) WHERE value = 'auto_approve')
  AND NOT EXISTS (SELECT 1 FROM json_each(invites.perms) WHERE value = 'auto_approve_shows');

UPDATE settings SET value = json_insert(value, '$[#]', 'auto_approve_shows')
WHERE grp = 'this_app' AND key = 'sign_in_new_people_perms' AND json_valid(value)
  AND EXISTS (SELECT 1 FROM json_each(settings.value) WHERE value = 'auto_approve')
  AND NOT EXISTS (SELECT 1 FROM json_each(settings.value) WHERE value = 'auto_approve_shows');

INSERT OR IGNORE INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by)
SELECT grp, 'ask_owner_auto_approve_shows', value, created_at, created_by, updated_at, updated_by
FROM settings WHERE grp = 'this_app' AND key = 'ask_owner_auto_approve';
