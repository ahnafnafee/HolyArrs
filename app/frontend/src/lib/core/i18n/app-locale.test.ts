import { afterEach, describe, expect, it, vi } from 'vitest';
import { appLocale, joined, lang, pluralKey, relativeLocale } from './i18n.svelte.ts';

describe('appLocale', () => {
	afterEach(() => {
		lang.value = 'en';
	});

	it('gives Thai dates the Gregorian year, not the Buddhist one', () => {
		lang.value = 'th' as typeof lang.value;
		const tag = appLocale();
		expect(tag).toBe('th-TH-u-ca-gregory');
		const shown = new Date(Date.UTC(2026, 10, 12)).toLocaleDateString(tag, { year: 'numeric', timeZone: 'UTC' });
		expect(shown).toContain('2026');
		expect(shown).not.toContain('2569');
	});

	it('leaves other languages as plain tags', () => {
		lang.value = 'de' as typeof lang.value;
		expect(appLocale()).toBe('de');
	});

	it('writes Sorani and Sindhi dates with the digits 0 to 9', () => {
		for (const code of ['ckb', 'sd'] as const) {
			lang.value = code;
			const shown = new Date(Date.UTC(2026, 10, 12)).toLocaleDateString(appLocale(), { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' });
			expect(shown, code).toMatch(/2026/);
			expect(shown, code).toMatch(/12/);
		}
	});

	it('joins names the way the language does, with its own words where Chrome has none', () => {
		expect(joined(['Sonarr', 'Radarr', 'Plex'])).toBe('Sonarr, Radarr, and Plex');
		lang.value = 'de';
		expect(joined(['Sonarr', 'Radarr'])).toBe('Sonarr und Radarr');
		lang.value = 'yo'; // no pack here: the English words, never those of another language
		expect(joined(['Sonarr'])).toBe('Sonarr');
		expect(joined(['Sonarr', 'Radarr', 'Plex'])).toBe('Sonarr, Radarr and Plex');
		expect(joined(['Sonarr', 'Radarr'], 'disjunction')).toBe('Sonarr or Radarr');
	});

	it('never shows "+3 d" where a browser has no words for it', () => {
		for (const code of ['ht', 'ckb', 'mg', 'gd', 'sd', 'ha', 'ig', 'so', 'xh', 'yo'] as const) {
			lang.value = code;
			for (const [n, unit] of [[3, 'day'], [-3, 'month'], [-1, 'year']] as const) expect(new Intl.RelativeTimeFormat(relativeLocale(), { numeric: 'always' }).format(n, unit), code).not.toMatch(/ [dmy]$/);
		}
	});

	it('uses a close language where the browser has no dates, as Chrome does', () => {
		vi.spyOn(Intl.DateTimeFormat, 'supportedLocalesOf').mockImplementation((l) => [l].flat().map(String).filter((x) => /^(en|fr|ur)/.test(x)));
		const near = (['ht', 'ckb', 'mg', 'gd', 'sd'] as const).map((code) => ((lang.value = code), appLocale()));
		vi.restoreAllMocks();
		expect(near).toEqual(['fr', 'en-GB', 'fr', 'en-GB', 'ur']);
	});

	it('uses the close language where the browser has no month names: Chrome knows Sindhi but writes "2026 M12"', () => {
		const real = Date.prototype.toLocaleDateString;
		vi.spyOn(Date.prototype, 'toLocaleDateString').mockImplementation(function (this: Date, l?: Intl.LocalesArgument, o?: Intl.DateTimeFormatOptions) { return l === 'sd' ? 'M12' : real.call(this, l, o); });
		lang.value = 'sd';
		const got = appLocale();
		vi.restoreAllMocks();
		expect(got).toBe('ur');
	});

	it('counts by English rules where the browser lacks the language, not by those of the device', () => {
		const real = Intl.PluralRules;
		vi.spyOn(Intl, 'PluralRules').mockImplementation(function (l?: Intl.LocalesArgument) { return new real(real.supportedLocalesOf(l as string).length ? l : 'ru'); } as never);
		(Intl.PluralRules as unknown as { supportedLocalesOf: unknown }).supportedLocalesOf = real.supportedLocalesOf.bind(real);
		const got = [0, 1, 2, 21].map((n) => pluralKey('x', n, 'ht'));
		vi.restoreAllMocks();
		expect(got).toEqual(['x.other', 'x.one', 'x.other', 'x.other']);
	});
});
