import { describe, expect, it } from 'vitest';
import { cardAction, cardTmdb, discoverCard, followsByTmdb, ownedMark, type ProviderItem } from './title-cards.ts';

const card = (c: Record<string, unknown>) => c as Parameters<typeof followsByTmdb>[0];
const year = new Date().getFullYear();

describe('followsByTmdb', () => {
	it('follows a show by TMDB id until it is in the library', () => {
		expect(followsByTmdb(card({ kind: 'show' }))).toBe(true);
		expect(followsByTmdb(card({ kind: 'show', titleId: 5 }))).toBe(false);
	});
	it('follows an unreleased movie by TMDB id', () => {
		expect(followsByTmdb(card({ kind: 'movie', year: year + 1 }))).toBe(true);
		expect(followsByTmdb(card({ kind: 'movie', titleId: 5, year: year + 1 }))).toBe(false);
		expect(followsByTmdb(card({ kind: 'movie', year: year - 1 }))).toBe(false);
		expect(followsByTmdb(card({ kind: 'movie', year }))).toBe(false);
		expect(followsByTmdb(card({ kind: 'movie' }))).toBe(false);
	});
	it('follows a coming card by TMDB id whatever its year', () => {
		expect(followsByTmdb(card({ kind: 'movie', fresh: { kind: 'coming' } }))).toBe(true);
		expect(followsByTmdb(card({ kind: 'movie', fresh: { kind: 'new' } }))).toBe(false);
	});
});

describe('cardTmdb', () => {
	it('reads the id from a TMDB ref of a movie or show', () => {
		expect(cardTmdb({ kind: 'movie', ref: 'tmdb:603' })).toBe('603');
		expect(cardTmdb({ kind: 'show', ref: 'tmdb:1396' })).toBe('1396');
	});
	it('gives nothing for other refs or kinds', () => {
		expect(cardTmdb({ kind: 'artist', ref: 'tmdb:1' })).toBe('');
		expect(cardTmdb({ kind: 'show', ref: 'mb:1' })).toBe('');
		expect(cardTmdb({ kind: 'movie' })).toBe('');
		expect(cardTmdb({ kind: 'movie', ref: '' })).toBe('');
	});
});

describe('owned on a media server', () => {
	const item = (extra: Partial<ProviderItem> = {}): ProviderItem => ({ tmdb_id: '603', kind: 'movie', name: 'The Matrix', in_library: false, ...extra });
	it('marks a card a media server holds as owned there, with no Request button', () => {
		const c = discoverCard(item({ owned_on: ['Debrid Plex', 'Jellyfin'] }), 'row');
		expect(c.ownedOn).toBe('Debrid Plex');
		expect(ownedMark(c, undefined, 'member')).toEqual({ state: 'available', label: 'On Debrid Plex' });
		expect(cardAction(c, { manage: false, ask: true })).toBeNull();
		// People who manage the Library may still add their own copy.
		expect(cardAction(c, { manage: true, ask: true })).toBe('add');
	});
	it('keeps the Library first: a title in the Library reads as in the Library', () => {
		const c = discoverCard(item({ in_library: true, title_id: 4, owned_on: ['Debrid Plex'] }), 'row');
		expect(c.ownedOn).toBeUndefined();
		expect(ownedMark(c, undefined, 'member')?.label).not.toContain('Debrid Plex');
	});
	it('leaves a card no server holds as it was', () => {
		const c = discoverCard(item(), 'row');
		expect(c.ownedOn).toBeUndefined();
		expect(cardAction(c, { manage: false, ask: true })).toBe('ask');
	});
});

describe('wide cover', () => {
	// Genre, mood and title-page rows draw wide cards straight from discoverCard (#1174).
	it('carries the wide picture beside the poster', () => {
		const c = discoverCard({ tmdb_id: '74', kind: 'movie', name: 'War of the Worlds', in_library: false, poster: 'p.jpg', backdrop: 'b.jpg' }, 'search-category');
		expect(c.wide).toBe('b.jpg');
		expect(c.image).toBe('p.jpg');
	});
});
