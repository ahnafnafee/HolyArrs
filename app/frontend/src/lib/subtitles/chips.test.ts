import { describe, expect, it } from 'vitest';
import { subtitleChips } from './chips.ts';

describe('subtitle chips on a copy', () => {
	it('lists every language once and says where each one is', () => {
		const chips = subtitleChips({
			subtitle_languages: ['en', 'de'],
			subtitle_sources: [
				{ language: 'en', place: 'built_in', origin: 'found', codec: 'PGS', forced: false, hearing_impaired: false },
				{ language: 'de', place: 'beside', origin: 'fetched', site: 'OpenSubtitles', forced: false, hearing_impaired: true },
				{ language: 'de', place: 'beside', origin: 'found', forced: true, hearing_impaired: false }
			]
		});
		expect(chips.map((c) => c.code)).toEqual(['EN', 'DE']);
		expect(chips[0].tip).toBe('Inside the video (PGS)');
		expect(chips[1].tip).toBe('From OpenSubtitles · Hearing-impaired\nFound beside the video · Forced');
	});
	it('names forced and hearing-impaired together, and keeps older languages beside the sources', () => {
		const chips = subtitleChips({
			subtitles: 'EN/fr',
			subtitle_sources: [{ language: 'de', place: 'beside', origin: 'found', forced: true, hearing_impaired: true }]
		});
		expect(chips.map((c) => c.code)).toEqual(['EN', 'FR', 'DE']);
		expect(chips[2].tip).toBe('Found beside the video · Forced · Hearing-impaired');
	});
	it('keeps working with facts from before (languages only) and odd input', () => {
		expect(subtitleChips({ subtitles: 'en/fr' }).map((c) => [c.code, c.tip])).toEqual([['EN', ''], ['FR', '']]);
		expect(subtitleChips(null)).toEqual([]);
		expect(subtitleChips({ subtitle_languages: [''], subtitle_sources: 'x' })).toEqual([]);
	});
});
