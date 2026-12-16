import { describe, expect, it } from 'vitest';
import type { DownloadRow } from '../core/types.ts';
import { byClient, indexesUnder } from './manage.ts';
import { groupRows } from './groups.ts';
import { counts, stageCounts, subCounts, tabsFor } from './status-tabs.ts';

function row(id: number, overrides: Partial<DownloadRow> = {}): DownloadRow {
	return {
		id,
		phase: 'downloading',
		state: 'downloading',
		label: 'Downloading',
		progress: 0.5,
		speed: 1000,
		up_speed: 100,
		protocol: 'torrent',
		downloader_id: 1,
		hash: `hash-${id}`,
		started_at: '2026-10-31T12:00:00Z',
		updated_at: '2026-10-31T12:00:00Z',
		...overrides
	} as DownloadRow;
}

describe('downloads linear helpers', () => {
	it('byClient groups thousands of rows per downloader in order', () => {
		const rows = Array.from({ length: 3000 }, (_, i) => row(i + 1, { downloader_id: (i % 3) + 1 }));
		const m = byClient(rows);
		expect(m.size).toBe(3);
		expect(m.get(1)?.length).toBe(1000);
		expect(m.get(1)?.[0].id).toBe(1);
		expect(m.get(1)?.[999].id).toBe(2998);
	});

	it('indexesUnder matches exact files, nested directories, trailing slashes, and empty keys linearly', () => {
		const files = [
			{ name: 'Season 1/ep1.mkv', index: 0 },
			{ name: 'Season 1/Subs/ep1.srt', index: 1 },
			{ name: 'Season 10/ep1.mkv', index: 2 },
			{ name: 'readme.txt', index: 3 },
			{ name: 'dir//nested.mkv', index: 4 },
			{ name: '/leading.mkv', index: 5 }
		];
		expect(indexesUnder(files, [])).toEqual([]);
		expect(indexesUnder(files, ['Season 1', 'readme.txt'])).toEqual([0, 1, 3]);
		expect(indexesUnder(files, ['dir/'])).toEqual([4]);
		expect(indexesUnder(files, [''])).toEqual([5]);
		expect(indexesUnder(files, ['Season 2'])).toEqual([]);

		// Scaling check: 5,000 files x 1,000 keys must stay fast.
		const manyFiles = Array.from({ length: 5000 }, (_, i) => ({
			name: `Show/Season ${i % 50}/Sub ${i % 5}/ep-${i}.mkv`,
			index: i
		}));
		const manyKeys = Array.from({ length: 1000 }, (_, i) => `Show/Season ${i % 25}/Sub ${i % 2}`);
		const t0 = performance.now();
		const hit = indexesUnder(manyFiles, manyKeys);
		const elapsed = performance.now() - t0;
		expect(hit.length).toBeGreaterThan(0);
		expect(elapsed).toBeLessThan(200);
	});

	it('groupRows preserves order and grouping for dense cross-seed groups', () => {
		const rows = Array.from({ length: 500 }, (_, i) => row(i + 1, { group: 'grp-a', started_at: `2026-10-31T12:${String(i % 60).padStart(2, '0')}:00Z` }));
		const grouped = groupRows(rows);
		expect(grouped).toHaveLength(1);
		expect(grouped[0].members).toHaveLength(500);
	});

	it('counts and subCounts produce identical results with a shared stageCounts map', () => {
		const rows = [
			row(1, { phase: 'downloading', state: 'downloading' }),
			row(2, { phase: 'paused', state: 'paused' }),
			row(3, { phase: 'seeding', state: 'seeding' }),
			row(4, { phase: 'failed', state: 'failed' })
		];
		const tabs = tabsFor(rows, true);
		const byStage = stageCounts(rows);
		expect(counts(rows, tabs, byStage)).toEqual(counts(rows, tabs));
		for (const tab of tabs) {
			expect(subCounts(rows, tab, byStage)).toEqual(subCounts(rows, tab));
		}
	});
});
