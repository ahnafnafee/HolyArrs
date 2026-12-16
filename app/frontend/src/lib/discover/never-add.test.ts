import { describe, expect, it } from 'vitest';
import { neverAddEntries } from './never-add.ts';
import type { NeverAddEntry } from '#lib/requests/index.ts';

const e = (id: number, kind: string, ids: Record<string, string>): NeverAddEntry => ({ id, kind, ids, name: 'x', reason: '', created_at: '' });

describe('neverAddEntries', () => {
	const list = [e(1, 'movie', { tmdb: '100' }), e(2, 'show', { tmdb: '100' }), e(3, 'show', { tvdb: '371028' }), e(4, 'show', { tmdb: '200' }), e(5, '', { tmdb: '300' })];
	it('matches the kind and the TMDB id', () => {
		expect(neverAddEntries(list, 'show', { tmdb: '100' }).map((n) => n.id)).toEqual([2]);
		expect(neverAddEntries(list, 'movie', { tmdb: '100' }).map((n) => n.id)).toEqual([1]);
	});
	it('matches an entry brought over with only a TVDB id', () => {
		expect(neverAddEntries(list, 'show', { tmdb: '94605', tvdb: '371028' }).map((n) => n.id)).toEqual([3]);
	});
	it('reads an entry with no kind as a movie, as the server does', () => {
		expect(neverAddEntries(list, 'movie', { tmdb: '300' }).map((n) => n.id)).toEqual([5]);
	});
	it('touches only entries that block the title', () => {
		const more = [e(7, 'movie', { imdb: 'tt1' }), e(8, 'show', { trakt: '5' })];
		expect(neverAddEntries(more, 'movie', { tmdb: '1', imdb: 'tt1' })).toEqual([]);
		expect(neverAddEntries(more, 'show', { tmdb: '1', trakt: '5' })).toEqual([]);
	});
	it('ignores empty ids and unlisted titles', () => {
		expect(neverAddEntries([e(6, 'show', { tmdb: '' })], 'show', { tmdb: '' })).toEqual([]);
		expect(neverAddEntries(list, 'show', { tmdb: '999' })).toEqual([]);
		expect(neverAddEntries([], 'movie', { tmdb: '1' })).toEqual([]);
	});
});
