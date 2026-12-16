-- The secrets import retains Source ids after deletion. Reserve those ids
-- too when upgrading a table whose remaining rows no longer reach them.
INSERT INTO sqlite_sequence(name, seq)
SELECT 'sources', 0
WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'sources');

UPDATE sqlite_sequence
SET seq = max(seq, coalesce((SELECT max(item_id) FROM import_created WHERE tbl = 'sources'), 0))
WHERE name = 'sources';
