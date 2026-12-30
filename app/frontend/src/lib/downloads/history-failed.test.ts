import { describe, expect, it } from 'vitest';
import serverLines from '#lib/core/i18n/messages/en/server-lines.json';
import type { EventRecord } from '../core/types.ts';
import { failedWhy, nameMismatch } from './history-failed.ts';
import { rowStep } from './history-search.ts';
import { tabKinds } from './history-tabs.ts';
import { groupDownloads } from './history.ts';

let id = 1000;
const ev = (Kind: string, extra: Partial<EventRecord> = {}): EventRecord => ({ ID: id--, At: '2026-12-28T10:00:00Z', Kind, Summary: Kind, TitleID: 1, ...extra });
const rejected = (reason: unknown, DownloadID = 7, import_id: unknown = 70) => ev('import_rejected', { DownloadID, SlotID: 3, Data: { import_id, release_id: 5, reason } });
// A rejection whose Data has no import_id key at all.
const unrun = (reason: string, DownloadID: number) => ev('import_rejected', { DownloadID, SlotID: 3, Data: { release_id: 5, reason } });
// The show import's own closing Event: written after every episode's rejection, so it is the newest, with the import and no reason.
const closing = (DownloadID: number, import_id: number) => ev('import_rejected', { DownloadID, SlotID: 1, Data: { import_id, result: [], slot_ids: [1, 2, 3], placed_slot_ids: [] } });
// What the strip shows: one group per failed row, read from Events newest first. Like the strip, it only gets the Problems kinds.
const strip = (events: EventRecord[]) => groupDownloads(events.filter((e) => tabKinds('problems')!.includes(e.Kind))).filter((r) => rowStep(r).failed).map(failedWhy);
const whyOf = (reason: unknown) => nameMismatch({ Kind: 'import_rejected', Data: { reason } });

const mismatches = [
	'file is 720p, name said 1080p',
	'file is 1440p (2560x1440), the Release name said 2160p',
	'file is 1440p (2560x1440), its file name said 2160p',
	'file is 576p (720x436, shown as 1018x436), the Release name said 1080p',
	'file is 576p (720x436, shown as 1018x436), its file name said 1080p',
	'file is 480p (640x480), the Release name said 720p',
	'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "Import 4K"',
	'file is 576p (720x436, shown as 1018x436), its file name said 1080p; as SD from TV it is not allowed by the Pick rules "copy in place"',
	'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "say "it is not allowed by the Pick rules ""'
];
const others = [
	'file is 1080p web, lower than the copy in place (2160p bluray)',
	"file is 720p web, which this Version's Pick rules don't allow, so it can't replace the copy in place; choose another Version",
	'the format of the file (ape) could not be read, so it may not replace the lossless copy in place',
	'file is lossy (mp3), lower than the lossless copy in place',
	'episode not found in the download',
	'audio is German, the Version wants English',
	'the file could not be read',
	'not what the name said',
	'Not what the name said',
	'the file is 720p, name said 1080p',
	'file is 1440p (2560x1440), the Release name said',
	'file is p, name said p',
	''
];

describe('name mismatch reasons', () => {
	it('knows the short and measured reasons, with either name and a pack suffix', () => {
		for (const r of mismatches) expect(whyOf(r), r).toBe(true);
	});
	// server-lines.json is built from the server's own lines, so a new wording of a size reason fails here instead of leaving the group.
	it('knows every size reason the server can write', () => {
		const lines = Object.values(serverLines as Record<string, string>).filter((l) => /\bname said \{\w+\}p/.test(l));
		expect(lines.length).toBeGreaterThan(0);
		for (const l of lines) expect(whyOf(l.replace(/\{\w+\}/g, '1080')), l).toBe(true);
	});
	it('leaves other rejections, loose words and odd data alone', () => {
		for (const r of others) expect(whyOf(r), r).toBe(false);
		for (const r of [undefined, null, 1080, ['file is 720p, name said 1080p'], { reason: 'file is 720p, name said 1080p' }]) expect(whyOf(r)).toBe(false);
		expect(nameMismatch({ Kind: 'import_rejected' })).toBe(false);
		expect(nameMismatch({ Kind: 'import_failed', Data: { reason: mismatches[0] } })).toBe(false);
		expect(nameMismatch({ Kind: 'stopped_looking', Data: { reason: mismatches[1] } })).toBe(false);
	});
});

describe('failed strip groups', () => {
	it('a movie whose file was smaller than its name gets its own group, other rejections stay under the rules', () => {
		const movie = (reason: string, d: number) => [rejected(reason, d, d * 10), ev('download_finished', { DownloadID: d }), ev('download_sent', { DownloadID: d, Data: { release_id: d } })];
		expect(strip([...movie(mismatches[1], 1), ...movie(others[0], 2), ...movie(mismatches[0], 3), ...movie(others[6], 4)])).toEqual(['mismatch', 'rules', 'mismatch', 'rules']);
	});

	it('a show pack counts once, as a mismatch when any episode of its import was one', () => {
		const pack = [closing(9, 90), rejected('episode not found in the download', 9, 90), rejected(mismatches[7], 9, 90), rejected('episode not found in the download', 9, 90), ev('download_finished', { DownloadID: 9 })];
		expect(strip(pack)).toEqual(['mismatch']);
		const missing = [closing(9, 90), rejected('episode not found in the download', 9, 90), rejected('episode not found in the download', 9, 90), ev('download_finished', { DownloadID: 9 })];
		expect(strip(missing)).toEqual(['rules']);
	});

	it('a pack where nothing came in and another episode could not be placed is a failed import: its closing Event is the newest failure', () => {
		const stuck = ev('import_failed', { DownloadID: 9, SlotID: 1, Data: { import_id: 90, result: [], slot_ids: [1, 2], placed_slot_ids: [] } });
		expect(strip([stuck, rejected(mismatches[1], 9, 90), ev('download_finished', { DownloadID: 9 })])).toEqual(['import']);
	});

	it("a newer pack import's closing Event does not take an older import's mismatch", () => {
		const older = [rejected('episode not found in the download', 9, 90), rejected(mismatches[6], 9, 90), ev('download_finished', { DownloadID: 9 })];
		expect(strip([closing(9, 91), rejected('episode not found in the download', 9, 91), ...older])).toEqual(['rules']);
		// Even with no episode rejection of its own.
		expect(strip([closing(9, 91), ...older])).toEqual(['rules']);
	});

	it('an older mismatch never wins over a newer failure on the same download', () => {
		const older = [rejected(mismatches[0], 4, 40), ev('download_finished', { DownloadID: 4 })];
		expect(strip([rejected(others[0], 4, 41), ...older])).toEqual(['rules']);
		expect(strip([ev('import_failed', { DownloadID: 4, Data: { reason: 'disk full' } }), ...older])).toEqual(['import']);
		expect(strip([ev('download_failed', { DownloadID: 4 }), ...older])).toEqual(['download']);
	});

	it('rejections that name no import, or an odd one, are each read on their own', () => {
		const done = ev('download_finished', { DownloadID: 4 });
		expect(unrun(others[0], 4).Data).not.toHaveProperty('import_id');
		expect(strip([unrun(others[0], 4), unrun(mismatches[0], 4), done])).toEqual(['rules']);
		expect(strip([unrun(others[0], 4), rejected(mismatches[0], 4, 40), done])).toEqual(['rules']);
		expect(strip([unrun(mismatches[0], 4), unrun(others[0], 4), done])).toEqual(['mismatch']);
		for (const odd of ['x', 0, -1, null, '40']) expect(strip([rejected(others[0], 4, odd), rejected(mismatches[0], 4, odd), done]), String(odd)).toEqual(['rules']);
	});

	it('a newer mismatch wins over an older other rejection', () => {
		expect(strip([rejected(mismatches[2], 4, 41), rejected(others[0], 4, 40), ev('download_finished', { DownloadID: 4 })])).toEqual(['mismatch']);
	});

	it('Stopped looking and the other groups stay as they were', () => {
		expect(strip([ev('stopped_looking', { TitleID: 2, Data: { reason: mismatches[0] } })])).toEqual(['rules']);
		expect(strip([ev('needs_decision', { TitleID: 3, Data: { reason: mismatches[0] } })])).toEqual(['decide']);
		expect(strip([ev('search_failed', { TitleID: 4 })])).toEqual(['indexer']);
		expect(strip([ev('subtitle_failed', { TitleID: 5 })])).toEqual(['subs']);
		// A lone rejection with no download is its own row.
		expect(strip([rejected(mismatches[3], 0)])).toEqual(['mismatch']);
		expect(strip([rejected(others[1], 0)])).toEqual(['rules']);
	});
});
