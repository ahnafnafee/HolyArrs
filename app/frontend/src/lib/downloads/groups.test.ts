import { describe, expect, it } from 'vitest';
import { expand, groupRows, trackerLine } from './groups.ts';
import type { DownloadRow } from '../core/types.ts';

const row = (id: number, o: Partial<DownloadRow> = {}): DownloadRow =>
	({ id, phase: 'done', state: 'seeding', label: '', text: '', progress: 1, speed: 0, active: false, name: `n${id}`, title: '', version: '', downloader: 'Q', size: 100, updated_at: '', can_act: true, protocol: 'torrent', downloader_id: 1, ...o }) as DownloadRow;

describe('groupRows', () => {
	it('joins one group into one row led by the HolyArrs download', () => {
		const rows = [row(-1, { group: 'g', client_item: true, outside: true, tracker: 'a', seeds: 2, peers: 1, up_speed: 10, ratio: 1 }), row(5, { group: 'g', tracker: 'b', seeds: 3, peers: 4, up_speed: 5, ratio: 2 }), row(6)];
		const out = groupRows(rows);
		expect(out.map((r) => r.id)).toEqual([5, 6]);
		const g = out[0];
		expect(g.members?.length).toBe(2);
		expect([g.seeds, g.peers, g.up_speed, g.ratio]).toEqual([5, 5, 15, 3]);
		expect(trackerLine(g)).toBe('b +1');
		expect(expand(out).map((r) => r.id)).toEqual([-1, 5, 6]);
	});
	it('takes the worst status', () => {
		const out = groupRows([row(1, { group: 'g' }), row(2, { group: 'g', phase: 'paused' }), row(3, { group: 'g', phase: 'failed' })]);
		expect(out[0].phase).toBe('failed');
	});
	it('picks a title-linked lead, else the oldest', () => {
		const a = groupRows([row(1, { group: 'g', client_item: true, outside: true, started_at: '2026-02' }), row(2, { group: 'g', client_item: true, outside: true, linked: true, started_at: '2026-03' })]);
		expect(a[0].id).toBe(2);
		const b = groupRows([row(1, { group: 'g', client_item: true, outside: true, started_at: '2026-03' }), row(2, { group: 'g', client_item: true, outside: true, started_at: '2026-01' })]);
		expect(b[0].id).toBe(2);
	});
	it('never joins across Downloaders, Usenet, a lone member or rows with no group', () => {
		const out = groupRows([row(1, { group: 'g' }), row(2, { group: 'g', downloader_id: 2 }), row(3, { group: 'h', protocol: 'usenet' }), row(4, { group: 'h', protocol: 'usenet' }), row(5), row(6)]);
		expect(out.map((r) => r.id)).toEqual([1, 2, 3, 4, 5, 6]);
		expect(out.every((r) => !r.members)).toBe(true);
	});
	it('says a plain tracker for a lone row', () => {
		expect(trackerLine(row(1, { tracker: 'x' }))).toBe('x');
		expect(trackerLine(row(1))).toBe('');
	});
});
