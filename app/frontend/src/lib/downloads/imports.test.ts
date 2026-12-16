import type { ImportRecord } from './types.ts';
import { byDownload, commonFolder, failReason, folder, placed, placedFolder, placedPath, statusDetail } from './imports.ts';
import { afterEach, describe, expect, it } from 'vitest';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import lines from '#lib/core/i18n/messages/en/server-lines.json';

const im = (ID: number, DownloadID: number | null, State: string, more: Partial<ImportRecord> = {}): ImportRecord => ({ ID, DownloadID, State, CreatedAt: '2026-10-27T10:00:00Z', ...more });

describe('byDownload', () => {
	it('keeps the newest import of each download and skips imports without one', () => {
		const m = byDownload([im(1, 8, 'failed'), im(3, 8, 'done'), im(2, 9, 'done'), im(4, null, 'done')]);
		expect([...m.keys()].sort()).toEqual([8, 9]);
		expect(m.get(8)?.ID).toBe(3);
	});
});

describe('placed', () => {
	it('says how and where, never the whole path', () => {
		const r = im(4, 11, 'done', {
			Plan: [{ source_file: 'a.mkv', target_path: 'C:\\media\\movies\\Se7en (1995)\\Se7en (1995) 1080p.mkv' }],
			Result: [{ source_file: 'a.mkv', outcome: 'placed', placed_by: 'hardlink' }]
		});
		expect(placed(r)).toEqual({ how: 'Added to the Library (no extra space used)', where: 'Se7en (1995)' });
	});
	it('counts the files of a partly done import, leaving out skipped ones', () => {
		const r = im(5, 12, 'partly_done', {
			Result: [
				{ source_file: 'a', outcome: 'placed', placed_by: 'copy' },
				{ source_file: 'b', outcome: 'failed', error: 'disk full' },
				{ source_file: 'c', outcome: 'skipped', placed_by: 'none' }
			]
		});
		expect(placed(r)?.how).toBe('1 of 2 files added to the Library');
	});
	it('is null when nothing was placed', () => {
		expect(placed(im(1, 8, 'failed', { Result: [{ source_file: 'a', outcome: 'skipped' }] }))).toBeNull();
		expect(placed(undefined)).toBeNull();
	});
	it('folder takes the last folder of a path', () => {
		expect(folder('/data/shows/Severance/Season 01/x.mkv')).toBe('Season 01');
		expect(folder('x.mkv')).toBe('');
	});
});

describe('failReason and statusDetail', () => {
	it('says why an import failed', () => {
		expect(failReason(im(1, 8, 'failed', { Result: [{ source_file: 'a', outcome: 'skipped' }] }))).toBe('no file could be placed');
		expect(failReason(im(1, 8, 'failed', { Result: [{ source_file: 'a', outcome: 'failed', error: 'target exists' }] }))).toBe('target exists');
		expect(failReason(im(1, 8, 'done'))).toBeNull();
	});
	it('says a failed import\'s server reason in the picked language, then shortens it (#2220)', () => {
		const start = { value: lang.value, words: lang.words };
		try {
			lang.value = 'es';
			lang.words = { ...start.words, ...Object.fromEntries(Object.entries(lines as Record<string, string>).map(([k, v]) => [k, `es:${v}`])) };
			const why = failReason(im(1, 8, 'failed', { Result: [{ source_file: 'a', outcome: 'failed', error: 'the name has no Spanish audio, which this Version needs' }] })) ?? '';
			expect(why).toMatch(/^es:the name has no español audio/i);
			expect(why.length).toBeLessThanOrEqual(78);
		} finally {
			lang.value = start.value;
			lang.words = start.words;
		}
	});
	it('says what an import in progress is doing, the same for a torrent and a Usenet download', () => {
		expect(statusDetail({ phase: 'downloading', state: 'downloading', progress: 1 }, undefined)).toBe('unpacking');
		expect(statusDetail({ phase: 'waiting_to_import', state: 'finished', progress: 1 }, undefined)).toBe('up next');
		expect(statusDetail({ phase: 'importing', state: 'finished', progress: 1 }, undefined)).toBe('placing files');
		expect(statusDetail({ phase: 'downloading', state: 'downloading', progress: 0.5 }, undefined)).toBe('');
	});
	it('puts a failed import\'s reason on a row in Problems, and nothing on a done row', () => {
		const failed = im(1, 8, 'failed', { Result: [{ source_file: 'a', outcome: 'skipped' }] });
		expect(statusDetail({ phase: 'needs_a_decision', state: 'finished', progress: 1 }, failed)).toBe('import failed: no file could be placed');
		expect(statusDetail({ phase: 'done', state: 'finished', progress: 1 }, im(2, 9, 'done'))).toBe('');
		expect(statusDetail({ phase: 'vanished', state: 'vanished', progress: 0 }, undefined)).toBe('removed outside HolyArrs');
		expect(statusDetail({ phase: 'import_refused', state: 'finished', progress: 1 }, undefined)).toBe('the files did not match');
		expect(statusDetail({ phase: 'import_refused', state: 'finished', progress: 1, refused_why: 'the file is 50 MB, too small to be the full video; likely a fake' }, undefined)).toBe('the file is 50 MB, too small to be the full video; likely a fake');
		expect(statusDetail({ phase: 'done', state: 'seeding', progress: 1, ratio: 1.5 }, undefined)).toBe('ratio 1.50');
	});
	it('says removal after seeding waits for the episodes a partly done import left (#521)', () => {
		expect(statusDetail({ phase: 'done', state: 'finished', progress: 1, cleanup_wait: ['S02E01', 'S02E02'] }, undefined)).toBe('removal on hold: S02E01, S02E02 still to import');
		expect(statusDetail({ phase: 'done', state: 'seeding', progress: 1, ratio: 1.5, cleanup_wait: ['S01E01', 'S01E02', 'S01E03', 'S01E04', 'S01E05', 'S01E06'] }, undefined))
			.toBe('removal on hold: S01E01, S01E02, S01E03, S01E04 +2 still to import');
	});
});

describe('placedPath', () => {
	const plan = (...targets: string[]) => ({ Plan: targets.map((t, i) => ({ source_file: `s${i}`, target_path: t })) }) as unknown as ImportRecord;
	it('shows the folder an album shares, never its first track', () => {
		const album = plan('/music/Cypress Hill/Skull & Bones (2000)/1-01 - Intro.flac', '/music/Cypress Hill/Skull & Bones (2000)/1-02 - Bones.flac', '/music/Cypress Hill/Skull & Bones (2000)/2-01 - Get Out.flac');
		expect(placedPath(album)).toBe('/music/Cypress Hill/Skull & Bones (2000)');
	});
	it('keeps a single file, and the shared folder of disc subfolders', () => {
		expect(placedPath(plan('/movies/Se7en (1995)/Se7en (1995).mkv'))).toBe('/movies/Se7en (1995)/Se7en (1995).mkv');
		expect(placedPath(plan('/music/A/B (2000)/Disc 1/01.flac', '/music/A/B (2000)/Disc 2/01.flac'))).toBe('/music/A/B (2000)');
		expect(placedPath(undefined)).toBe('');
		expect(placedPath({ Plan: [{ source_file: 'x' }] } as unknown as ImportRecord)).toBe('');
	});
	it('keeps Windows paths in their own style', () => {
		expect(commonFolder(['D:\\Music\\A\\01.flac', 'D:\\Music\\A\\02.flac'])).toBe('D:\\Music\\A');
		expect(commonFolder(['/a/x.flac'])).toBe('/a');
	});
	it('never offers a bare root as the shared folder', () => {
		expect(placedPath(plan('/music/a.flac', '/movies/b.mkv'))).toBe('');
		expect(commonFolder(['C:\\a\\1.flac', 'D:\\b\\2.flac'])).toBe('');
		expect(commonFolder(['C:\\Movies\\X\\x.mkv', 'C:\\TV\\Y\\e1.mkv'])).toBe('');
		expect(commonFolder(['\\\\nas\\music\\A\\1.flac', '\\\\nas\\tv\\S\\e.mkv'])).toBe('');
		expect(commonFolder(['C:\\Music\\A\\1.flac', 'C:\\Music\\A\\2.flac'])).toBe('C:\\Music\\A');
		expect(commonFolder(['\\\\nas\\m\\A\\1.flac', '\\\\nas\\m\\A\\2.flac'])).toBe('\\\\nas\\m\\A');
		expect(placedPath(plan('/music/Al/01.flac', '/music/Album2/01.flac'))).toBe('/music');
	});
	it('placedFolder gives a single file its own folder', () => {
		expect(placedFolder(plan('/movies/Se7en (1995)/Se7en (1995).mkv'))).toBe('/movies/Se7en (1995)');
		expect(placedFolder(plan('/tv/S/Season 1/e1.mkv', '/tv/S/Season 1/e2.mkv'))).toBe('/tv/S/Season 1');
		expect(placedFolder(undefined)).toBe('');
	});
});

describe('statusDetail while a plugin works', () => {
	it("shows the plugin's reason, or nothing", () => {
		const held = { phase: 'waiting_to_import', state: 'finished', progress: 1, processing: true };
		expect(statusDetail({ ...held, processing_note: 'encoding, 40%' }, undefined)).toBe('encoding, 40%');
		expect(statusDetail(held, undefined)).toBe('');
	});
});
