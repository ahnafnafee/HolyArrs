import { describe, expect, it } from 'vitest';
import { lookupMatches, lookupPath } from './title-lookup.ts';

describe('looking a title up', () => {
	it('sends the whole text, so a name that ends in a year is found', () => {
		expect(lookupPath('movie', 'Paper Harbor (2025)')).toBe('/titles/lookup?term=Paper%20Harbor%20(2025)');
		expect(lookupPath('movie', ' tmdb:603 ')).toBe('/titles/lookup?term=tmdb%3A603');
		expect(lookupPath('show', 'Lab & Co 1990', 'tvmaze')).toBe('/shows/lookup?term=Lab%20%26%20Co%201990&source=tvmaze');
		expect(lookupPath('artist', 'mbid:1')).toBe('/artists/lookup?term=mbid%3A1');
	});

	it('gives every kind an id the server takes, and leaves out a movie with none', async () => {
		const get = (v: unknown) => (async () => v) as <T>(p: string) => Promise<T>;
		expect(await lookupMatches('movie', 'x', '', get({ movies: [{ name: 'A', year: 1972, ids: { tmdb: '5' }, title_id: 9 }, { name: 'B', ids: {} }] }))).toEqual([{ key: 'tmdb:5', name: 'A', year: 1972, poster: undefined, title_id: 9 }]);
		expect((await lookupMatches('show', 'x', '', get({ shows: [{ name: 'S', source: 'tvdb', ids: { tmdb: '1', tvdb: '2' } }] })))[0].key).toBe('tvdb:2');
		expect((await lookupMatches('artist', 'x', '', get({ artists: [{ mbid: 'm', name: 'Band', disambiguation: 'UK' }] })))[0]).toMatchObject({ key: 'mbid:m', name: 'Band (UK)' });
	});

	it('goes on asking when one try fails', async () => {
		let n = 0;
		const get = (async () => {
			if (++n === 2) throw new Error('busy');
			return n < 3 ? { artists: [], pending: true } : { artists: [{ mbid: 'm', name: 'Band' }] };
		}) as <T>(p: string) => Promise<T>;
		expect(await lookupMatches('artist', 'band', '', get, [0, 0, 0])).toHaveLength(1);
	});

	it('asks again while an artist search is still running', async () => {
		let n = 0;
		const get = (async () => (++n < 3 ? { artists: [], pending: true } : { artists: [{ mbid: 'm', name: 'Band' }] })) as <T>(p: string) => Promise<T>;
		expect(await lookupMatches('artist', 'band', '', get, [0, 0, 0])).toHaveLength(1);
		expect(n).toBe(3);
	});
});
