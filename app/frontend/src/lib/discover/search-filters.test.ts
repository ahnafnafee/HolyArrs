import { describe, expect, it } from 'vitest';
import { filterCount, filterQuery, genreState, noFilters, readFilters, stepGenre, writeFilters } from './search-filters.ts';

describe('search filters', () => {
	it('reads only sane values from the address', () => {
		const f = readFilters(new URL('http://x/search?yf=1972&yt=99999&rmin=8&rmax=6&g=Horror,Horror,<x>&no=Anime,Horror'));
		expect(f).toEqual({ yearFrom: 1972, yearTo: null, minRating: 6, maxRating: 8, genres: ['Horror'], without: ['Anime'] });
		expect(readFilters(new URL('http://x/search?rmin=7.5&rmax=10&yf=abc'))).toEqual(noFilters());
		expect(readFilters(new URL('http://x/search?rating=7')).minRating).toBe(7);
	});
	it('round-trips through the address and clears unset ones', () => {
		const f = { yearFrom: 1985, yearTo: 1985, minRating: 6, maxRating: 8, genres: ['Science Fiction'], without: ['Anime', 'Family'] };
		const url = writeFilters(new URL('http://x/search?q=a&rating=9'), f);
		expect(readFilters(url)).toEqual(f);
		expect(writeFilters(url, noFilters()).search).toBe('?q=a');
	});
	it('steps a genre from none to in to out to none', () => {
		let f = noFilters();
		f = stepGenre(f, 'Horror');
		expect(genreState(f, 'Horror')).toBe('in');
		f = stepGenre(f, 'Horror');
		expect([genreState(f, 'Horror'), f.genres, f.without]).toEqual(['out', [], ['Horror']]);
		f = stepGenre(f, 'Horror');
		expect(f).toEqual(noFilters());
	});
	it('counts and builds the server query', () => {
		const f = { yearFrom: 1972, yearTo: 1982, minRating: 6, maxRating: 8, genres: ['Drama'], without: ['Anime'] };
		expect(filterCount(f)).toBe(4);
		expect(filterQuery(f, 'movie')).toBe('&year_from=1972&year_to=1982&min_rating=6&max_rating=8&genres=Drama&without=Anime&kind=movie');
		expect(filterQuery(noFilters(), 'movie')).toBe('');
	});
});
