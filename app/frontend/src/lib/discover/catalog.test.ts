import { describe, expect, it } from 'vitest';
import { CATALOG_COUNTRIES, catalogPath, cyclePick, emptyFilter, filtering, parseFilter, writeFilter } from './catalog.ts';

describe('catalog filters', () => {
	it('round-trips through the address and leaves other parts alone', () => {
		const f = { ...emptyFilter(), sort: 'score' as const, with: ['35'], without: ['16'], from: '2015-01-01', min: 7, nolang: ['ru'], origin: 'US' };
		const q = new URLSearchParams('type=movies');
		writeFilter(q, f);
		expect(q.get('type')).toBe('movies');
		expect(parseFilter(q)).toEqual(f);
		writeFilter(q, emptyFilter());
		expect(q.toString()).toBe('type=movies');
	});

	it('drops junk from the address', () => {
		expect(parseFilter(new URLSearchParams('sort=x&with=a,35&from=2015&min=11&lang=eng,fr&origin=usa'))).toEqual({ ...emptyFilter(), with: ['35'], lang: ['fr'] });
	});

	it('reads a country of origin in either case and offers every country once', () => {
		expect(parseFilter(new URLSearchParams('origin=kr')).origin).toBe('KR');
		expect(parseFilter(new URLSearchParams('origin=K1')).origin).toBe('');
		expect(parseFilter(new URLSearchParams('origin=ß')).origin).toBe('');
		expect(new Set(CATALOG_COUNTRIES).size).toBe(CATALOG_COUNTRIES.length);
		expect(CATALOG_COUNTRIES).toEqual(expect.arrayContaining(['US', 'GB', 'KR', 'XK', 'BZ']));
		expect(CATALOG_COUNTRIES).not.toContain('EU');
		expect(CATALOG_COUNTRIES.every((c) => /^[A-Z]{2}$/.test(c))).toBe(true);
	});

	it('is on when anything is picked, a sort included', () => {
		expect(filtering(emptyFilter())).toBe(false);
		expect(filtering({ ...emptyFilter(), sort: 'newest' })).toBe(true);
	});

	it('asks for the tab, the picks and the page', () => {
		expect(catalogPath('all', { ...emptyFilter(), min: 7 }, 1)).toBe('/explore/catalog?type=all&min=7');
		expect(catalogPath('shows', emptyFilter(), 3)).toBe('/explore/catalog?type=shows&page=3');
		expect(catalogPath('movies', { ...emptyFilter(), origin: 'US' }, 1)).toBe('/explore/catalog?type=movies&origin=US');
		const mine = { ...emptyFilter(), mine: true };
		expect(catalogPath('movies', mine, 1, { ids: [8, 337], region: 'US' })).toBe('/explore/catalog?type=movies&services=8%7C337&region=US');
		expect(catalogPath('movies', mine, 1, { ids: [], region: 'US' })).toBe('/explore/catalog?type=movies');
	});

	it('cycles a pick off, shown, left out', () => {
		expect(cyclePick([], [], 'ru')).toEqual([['ru'], []]);
		expect(cyclePick(['ru'], [], 'ru')).toEqual([[], ['ru']]);
		expect(cyclePick([], ['ru'], 'ru')).toEqual([[], []]);
		expect(cyclePick(['en'], [], 'fr', 1)).toEqual([['en'], ['fr']]);
	});
});
