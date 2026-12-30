import assert from 'node:assert/strict';
import { test } from 'vitest';
import { atRisk, matches, type DiskReport } from './disk-check.ts';

const clean: DiskReport = { folder_id: 1, empty: false, mostly_gone: false, checked: 3, unread: 0, gone: [], back: [], titles: [], still_missing: [], gone_total: 0, back_total: 0, titles_total: 0, still_missing_total: 0, still_left: 0, still_mostly_gone: false, no_files: 2 };

test('a folder matches only when nothing differs and it could be read', () => {
	assert.equal(matches(clean), true);
	assert.equal(matches({ ...clean, reason: 'gone' }), false);
	assert.equal(matches({ ...clean, gone_total: 1 }), false);
	assert.equal(matches({ ...clean, titles_total: 1 }), false);
	assert.equal(matches({ ...clean, still_missing_total: 1 }), false);
	assert.equal(matches({ ...clean, still_left: 1 }), false);
});

test('an empty or mostly gone folder may be an unmounted drive', () => {
	assert.equal(atRisk(clean), false);
	assert.equal(atRisk({ ...clean, empty: true }), true);
	assert.equal(atRisk({ ...clean, mostly_gone: true }), true);
});
