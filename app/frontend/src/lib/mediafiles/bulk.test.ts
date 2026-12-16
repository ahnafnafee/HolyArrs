import { describe, expect, it } from 'vitest';
import { bulkKeptLines, relinkLinks, type RelinkCopy } from './bulk.ts';

describe('bulkKeptLines', () => {
	it('lists real reasons biggest first and leaves out unchosen files', () => {
		expect(bulkKeptLines({ kept: 9, found: 2, look_only: 5, missing: 0 })).toEqual([
			{ key: 'mediafiles.bulk.keptLook', n: 5 },
			{ key: 'mediafiles.bulk.keptFound', n: 2 }
		]);
	});
});

describe('relinkLinks', () => {
	const c = (id: number, pick = ''): RelinkCopy => ({ title_id: id, name: `t${id}`, kind: 'movie', version_id: id * 10, label: 'Main', folder: 'old', missing: 1, folders: [], pick });
	it('sends only ticked copies that have a folder', () => {
		const copies = [c(1, 'A'), c(2), c(3, 'C')];
		expect(relinkLinks(copies, { '1:10': true, '2:20': true, '3:30': false }, { '1:10': 'A', '2:20': '', '3:30': 'C' })).toEqual([
			{ title_id: 1, version_id: 10, folder: 'A' }
		]);
	});
});
