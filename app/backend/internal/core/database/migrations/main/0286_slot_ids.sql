-- Downloads, Releases, Jobs and notices keep a Slot's id after the Slot is
-- gone, so never hand a removed id to another Slot. Copying the ids seeds the
-- counter at the largest one; renaming the table keeps that counter.
CREATE TABLE slots_new (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at TEXT NOT NULL, created_by TEXT NOT NULL,
    updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
    item_id            INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    version_id         INTEGER NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
    state              TEXT NOT NULL CHECK (state IN ('not_out_yet', 'wanted', 'searching', 'held', 'chosen', 'downloading', 'stalled', 'failed', 'importing', 'needs_a_decision', 'rejected', 'in_library', 'better_wanted', 'removed')),
    file_id            INTEGER REFERENCES files(id) ON DELETE SET NULL,
    good_enough        INTEGER NOT NULL DEFAULT 0,
    held_release_id    INTEGER REFERENCES releases(id) ON DELETE SET NULL,
    active_download_id INTEGER REFERENCES downloads(id) ON DELETE SET NULL,
    last_reason        TEXT,
    next_try_at        TEXT,
    chosen_release_id  INTEGER REFERENCES releases(id) ON DELETE SET NULL,
    keep_up_to_date    INTEGER,
    UNIQUE (item_id, version_id)
);

INSERT INTO slots_new(id, created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id, good_enough,
    held_release_id, active_download_id, last_reason, next_try_at, chosen_release_id, keep_up_to_date)
SELECT id, created_at, created_by, updated_at, updated_by, item_id, version_id, state, file_id, good_enough,
    held_release_id, active_download_id, last_reason, next_try_at, chosen_release_id, keep_up_to_date FROM slots ORDER BY id;

DROP TABLE slots;
ALTER TABLE slots_new RENAME TO slots;

CREATE INDEX slots_state ON slots(state, next_try_at);
CREATE INDEX slots_held_release ON slots(held_release_id) WHERE held_release_id IS NOT NULL;
CREATE INDEX slots_chosen_release ON slots(chosen_release_id) WHERE chosen_release_id IS NOT NULL;
CREATE INDEX slots_active_download ON slots(active_download_id);
CREATE INDEX slots_file ON slots(file_id);
CREATE INDEX slots_version ON slots(version_id);

-- Ids of Slots removed before this step are passed over too, as far as a
-- record here still names them.
INSERT INTO sqlite_sequence(name, seq)
SELECT 'slots', 0 WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'slots');

UPDATE sqlite_sequence SET seq = max(seq,
    coalesce((SELECT max(CAST(j.value AS INTEGER)) FROM downloads d, json_each(CASE WHEN json_valid(d.slot_ids) THEN d.slot_ids ELSE '[]' END) j), 0),
    coalesce((SELECT max(CAST(j.value AS INTEGER)) FROM client_links c, json_each(CASE WHEN json_valid(c.slot_ids) THEN c.slot_ids ELSE '[]' END) j), 0),
    coalesce((SELECT max(CAST(j.value AS INTEGER)) FROM releases r, json_each(CASE WHEN json_valid(r.matched_slot_ids) THEN r.matched_slot_ids ELSE '[]' END) j), 0),
    coalesce((SELECT max(CAST(json_extract(subject, '$.id') AS INTEGER)) FROM jobs WHERE json_valid(subject) AND json_extract(subject, '$.type') = 'slot'), 0),
    coalesce((SELECT max(CAST(j.value AS INTEGER)) FROM imports i, json_each(CASE WHEN json_valid(i.plan) THEN i.plan ELSE '[]' END) p,
        json_each(CASE WHEN p.type = 'object' THEN p.value ELSE '{}' END, '$.target_slot_ids') j), 0),
    coalesce((SELECT max(slot_id) FROM downloader_attempts), 0),
    coalesce((SELECT max(slot_id) FROM new_episode_notices), 0))
WHERE name = 'slots';
