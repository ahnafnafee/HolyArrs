// The reasons a file was refused for a smaller picture than its name claims (importer upgrade.go smallerWhy and notAllowedAs):
// shown in the picked language with the frame and the Pick rules name as written, and never read for what to fix.
import { afterEach, describe, expect, it } from 'vitest';
import en from '../core/i18n/messages/en/server-lines.json';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { decisionFix, packImportAgain, reasonKind, reasonWords } from './decision-fix.ts';
import { groupDecisions } from './downloaders.ts';
import type { Decision } from '../core/types.ts';

const start = { value: lang.value, words: lang.words };
afterEach(() => {
	lang.value = start.value;
	lang.words = start.words;
});

// Stand-in German words for the lines these reasons are made of; every other line stays English.
const de: Record<string, string> = {
	'server.importer.file-is-p-x-the-release': 'Datei ist {size}p ({w}x{h}), der Release-Name sagte {claim}p',
	'server.importer.file-is-p-x-its-file': 'Datei ist {size}p ({w}x{h}), ihr Dateiname sagte {claim}p',
	'server.importer.file-is-p-x-shown-as-2': 'Datei ist {size}p ({w}x{h}, gezeigt als {shown}x{h2}), der Release-Name sagte {claim}p',
	'server.importer.file-is-p-x-shown-as': 'Datei ist {size}p ({w}x{h}, gezeigt als {shown}x{h2}), ihr Dateiname sagte {claim}p',
	'server.importer.as-it-is-not-allowed-by': '{d}; als {step} erlauben die Auswahlregeln „{rules}“ sie nicht',
	'server.importer.file-is-p-name-said-p': 'Datei ist {fr}p, Name sagte {rr}p',
	'server.importer.file-is-p-name-said-p-2': 'Datei ist {real}p, Name sagte {value}p',
	'downloads.pr.steps.1080p_web': '1080p Web',
	'downloads.pr.steps.sd_tv': 'SD vom Fernsehen',
	'server.sources.offline-mode-is-on': 'Offline-Modus ist an'
};
function speak() {
	lang.value = 'de';
	lang.words = { ...(en as Record<string, string>), ...de };
}

describe('picture size reasons', () => {
	it('has a line for each reason the importer sends', () => {
		const lines = Object.values(en as Record<string, string>);
		for (const line of [
			'file is {size}p ({w}x{h}), the Release name said {claim}p',
			'file is {size}p ({w}x{h}), its file name said {claim}p',
			'file is {size}p ({w}x{h}, shown as {shown}x{h2}), the Release name said {claim}p',
			'file is {size}p ({w}x{h}, shown as {shown}x{h2}), its file name said {claim}p',
			'{d}; as {step} it is not allowed by the Pick rules "{rules}"',
			// Older stored reasons keep their lines.
			'file is {fr}p, name said {rr}p',
			'file is {real}p, name said {value}p'
		])
			expect(lines).toContain(line);
	});

	it('says each reason in the picked language with the frame as read', () => {
		speak();
		for (const [line, want] of [
			['file is 1440p (2560x1440), the Release name said 2160p', 'Datei ist 1440p (2560x1440), der Release-Name sagte 2160p'],
			['file is 1440p (2560x1440), its file name said 2160p', 'Datei ist 1440p (2560x1440), ihr Dateiname sagte 2160p'],
			['file is 576p (720x436, shown as 1018x436), the Release name said 1080p', 'Datei ist 576p (720x436, gezeigt als 1018x436), der Release-Name sagte 1080p'],
			['file is 576p (720x436, shown as 1018x436), its file name said 1080p', 'Datei ist 576p (720x436, gezeigt als 1018x436), ihr Dateiname sagte 1080p'],
			['file is 1080p (1920x1080), the Release name said 1440p', 'Datei ist 1080p (1920x1080), der Release-Name sagte 1440p'],
			['file is 540p (960x540), its file name said 720p', 'Datei ist 540p (960x540), ihr Dateiname sagte 720p'],
			// Stored before the frame was named.
			['file is 1080p, name said 2160p', 'Datei ist 1080p, Name sagte 2160p']
		])
			expect(serverWords(line)).toBe(want);
	});

	it('adds the step and the Pick rules name, as written, to a pack file left out', () => {
		speak();
		for (const [line, want] of [
			[
				'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "4K"',
				'Datei ist 1440p (2560x1440), der Release-Name sagte 2160p; als 1080p Web erlauben die Auswahlregeln „4K“ sie nicht'
			],
			[
				'file is 1440p (2560x1440), its file name said 2160p; as 1080p web it is not allowed by the Pick rules "Import 4K"',
				'Datei ist 1440p (2560x1440), ihr Dateiname sagte 2160p; als 1080p Web erlauben die Auswahlregeln „Import 4K“ sie nicht'
			],
			[
				'file is 480p (640x480, shown as 854x480), the Release name said 1080p; as SD from TV it is not allowed by the Pick rules "copy in place"',
				'Datei ist 480p (640x480, gezeigt als 854x480), der Release-Name sagte 1080p; als SD vom Fernsehen erlauben die Auswahlregeln „copy in place“ sie nicht'
			],
			[
				'file is 576p (720x436, shown as 1018x436), its file name said 1080p; as SD from TV it is not allowed by the Pick rules "Offline mode is on"',
				'Datei ist 576p (720x436, gezeigt als 1018x436), ihr Dateiname sagte 1080p; als SD vom Fernsehen erlauben die Auswahlregeln „Offline mode is on“ sie nicht'
			]
		])
			expect(serverWords(line)).toBe(want);
		// The decision API starts the line with a capital and ends it with a full stop.
		expect(reasonWords('File is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "4K".')).toBe('Datei ist 1440p (2560x1440), der Release-Name sagte 2160p; als 1080p Web erlauben die Auswahlregeln „4K“ sie nicht.');
	});

	it('stays English as sent in English', () => {
		lang.value = 'en';
		const line = 'file is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "4K"';
		expect(serverWords(line)).toBe(line);
	});
});

describe('picture size reasons and what to fix', () => {
	const ep = (n: number) => ({ season: 1, episode: n, label: `S01E0${n}`, state: 'needs_a_decision' });
	const dec = (slot: number, reason: string, extra: Partial<Decision> = {}): Decision =>
		({
			slot_id: slot,
			title_id: 1,
			title: 'Copper Valley',
			version: 'Main',
			versions: 1,
			why: 'ran_out',
			reason,
			has_copy: false,
			since: '2026-10-13T10:00:00Z',
			kind: 'show',
			episode: ep(slot),
			download_id: 9,
			pack_slot_ids: [1, 2],
			...extra
		}) as Decision;
	const said = (name: string) => `File is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "${name}".`;

	it('never takes Pick rules named for an import or the copy in place as the reason', () => {
		for (const name of ['4K', 'Import 4K', 'copy in place', 'HOLYARRS_SAVE_PATH']) {
			for (const kind of ['movie', 'show'] as const) {
				const d = dec(1, said(name), { kind });
				expect(decisionFix(d)).toBe('search');
				expect(reasonKind(d)).toBe('plain');
			}
		}
		// A refusal about the copy in place still leads with another Version.
		expect(decisionFix(dec(1, 'File is 1080p web, lower than the copy in place (4K web (2160p)).', { kind: 'movie', why: 'conflict' }))).toBe('version');
	});

	it('keeps the episodes of one pack on one card whatever the rules are called', () => {
		const groups = groupDecisions([dec(2, said('Import 4K')), dec(1, said('copy in place')), dec(5, said('4K'), { download_id: 3, pack_slot_ids: [5] })]);
		expect(groups.map((g) => g.key)).toEqual(['pack-9', 'slot-5']);
		expect(groups[0].items.map((d) => d.slot_id)).toEqual([1, 2]);
		expect(packImportAgain(groups[0].items)).toBe(false);
	});
});
