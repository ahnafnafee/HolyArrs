// A file refused for a smaller picture than its name said shows that reason on the decision card, as the
// decision API sends it (capital first letter, full stop): a frame size such as 2560x1440 is not raw system text.
import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import { plainReason } from '../core/plain.ts';
import DecisionPanel from './DecisionPanel.svelte';
import type { Decision } from '../core/types.ts';

const base: Decision = { slot_id: 1, title_id: 2, title: 'Dune: Part Two', year: 2024, kind: 'movie', version: 'Main', versions: 1, why: 'ran_out', reason: '', has_copy: false, since: new Date().toISOString() } as Decision;
const ep = (n: number) => ({ season: 1, episode: n, label: `S01E0${n}`, state: 'needs_a_decision' });
const episode = (n: number, reason: string): Decision => ({ ...base, slot_id: n, title: 'Copper Valley', kind: 'show', reason, episode: ep(n), download_id: 9, pack_slot_ids: [1, 2] }) as Decision;

const entities: Record<string, string> = { '&quot;': '"', '&#39;': "'", '&amp;': '&', '&lt;': '<', '&gt;': '>' };
// The visible reason of each card, as a person reads it.
function reasons(items: Decision[]): string[] {
	const { body } = render(DecisionPanel, { props: { items } });
	return [...body.matchAll(/data-testid="decision-reason"[^>]*>([\s\S]*?)<\/span>/g)].map((m) => m[1].replace(/<!--[\s\S]*?-->/g, '').replace(/&(?:quot|#39|amp|lt|gt);/g, (e) => entities[e]).trim());
}

const film = 'File is 1440p (2560x1440), the Release name said 2160p.';
const shown = 'File is 576p (720x436, shown as 1018x436), the Release name said 1080p.';
const full = 'File is 1080p (1920x1080), its file name said 2160p.';
const pack = 'File is 1440p (2560x1440), the Release name said 2160p; as 1080p web it is not allowed by the Pick rules "Import 4K".';

describe('Needs a decision shows a smaller picture than the name said', () => {
	it('shows the line exactly as sent for a movie', () => {
		for (const reason of [film, shown, full]) expect(reasons([{ ...base, reason }])).toEqual([reason]);
	});

	it('shows each episode of a pack with the step and the Pick rules name as written', () => {
		expect(reasons([episode(1, pack), episode(2, pack)])).toEqual([pack, pack]);
	});

	it('shows the line in the picked language', () => {
		const { value, words } = lang;
		try {
			lang.value = 'de';
			lang.words = {
				...words,
				'server.importer.file-is-p-x-the-release': 'Datei ist {size}p ({w}x{h}), der Release-Name sagte {claim}p',
				'server.importer.as-it-is-not-allowed-by': '{d}; als {step} erlauben die Auswahlregeln „{rules}“ sie nicht',
				'downloads.pr.steps.1080p_web': '1080p Web'
			};
			expect(reasons([{ ...base, reason: film }])).toEqual(['Datei ist 1440p (2560x1440), der Release-Name sagte 2160p.']);
			expect(reasons([episode(1, pack), episode(2, pack)])).toEqual([
				'Datei ist 1440p (2560x1440), der Release-Name sagte 2160p; als 1080p Web erlauben die Auswahlregeln „Import 4K“ sie nicht.',
				'Datei ist 1440p (2560x1440), der Release-Name sagte 2160p; als 1080p Web erlauben die Auswahlregeln „Import 4K“ sie nicht.'
			]);
		} finally {
			lang.value = value;
			lang.words = words;
		}
	});

	it('still hides raw system text behind a plain line', () => {
		for (const reason of ['0xC0000005 in CreateFile.', 'Error 0x8007000E: ENOSPC.', 'open /data/x.mkv: permission denied.'])
			expect(reasons([{ ...base, reason }])).toEqual(['Something went wrong with the files.']);
		for (const raw of ['the file could not be placed: code 0x80070005', 'HRESULT=0xdeadbeef', 'failed (0x0000dead)']) expect(plainReason(raw).detail).toBe(raw);
		for (const size of ['file is 1440p (2560x1440), the Release name said 2160p', 'file is 2160p (3840x1600), the Release name said 4320p', 'file is 1080p (1920x1080), its file name said 1440p'])
			expect(plainReason(size)).toEqual({ text: size });
	});
});
