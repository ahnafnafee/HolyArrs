-- Asking for 4K becomes its own permission, ask_four_k (#1102). New members
-- start without it. Everyone who could ask before could pick the 4K line,
-- so each of them is given it here and nobody loses 4K on upgrade. Open
-- invite links and a saved New people list are left alone: people who join
-- from now on start without 4K unless the owner ticks it.
UPDATE users SET perms = json_insert(perms, '$[#]', 'ask_four_k')
WHERE json_valid(perms)
  AND EXISTS (SELECT 1 FROM json_each(users.perms) WHERE value = 'ask')
  AND NOT EXISTS (SELECT 1 FROM json_each(users.perms) WHERE value = 'ask_four_k');
