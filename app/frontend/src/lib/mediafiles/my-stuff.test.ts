import { describe, expect, it } from 'vitest';
import { isMine, rememberMine, remembersMine } from './my-stuff.svelte.ts';
import { libraryAddress, readFilter } from './library-url.ts';
import { noFilter } from './table.ts';
import { watchedIndex } from './watched.ts';

function memory() {
	const m = new Map<string, string>();
	return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
}
const at = (s: string) => new URLSearchParams(s);

describe('My Stuff', () => {
	it('holds what the person follows or watched, and nothing else', () => {
		const seen = watchedIndex({ enabled: true, linked: true, movies: [2], shows: { 3: { 1: 1 } } });
		expect([1, 2, 3, 4].filter((id) => isMine({ id }, new Set([1]), seen))).toEqual([1, 2, 3]);
	});
	it('is remembered per person, so a shared browser keeps them apart', () => {
		const store = memory();
		rememberMine(7, true, store);
		expect(remembersMine(at(''), 7, store)).toBe(true);
		expect(remembersMine(at(''), 8, store)).toBe(false);
		rememberMine(7, false, store);
		expect(remembersMine(at(''), 7, store)).toBe(false);
	});
	it('comes back on another shelf or sort, never on a link with its own filter', () => {
		const store = memory();
		rememberMine(7, true, store);
		for (const s of ['kind=show', 'kind=movie&sort=name&dir=asc']) expect(remembersMine(at(s), 7, store), s).toBe(true);
		for (const s of ['show=missing', 'kind=movie&folder=2', 'q=dune', 'mine=1']) expect(remembersMine(at(s), 7, store), s).toBe(false);
	});
	it('survives broken storage', () => {
		const broken = { getItem: () => { throw new Error('off'); }, setItem: () => { throw new Error('full'); } };
		expect(remembersMine(at(''), 7, broken)).toBe(false);
		expect(() => rememberMine(7, true, broken)).not.toThrow();
	});
	it('stays in the page address', () => {
		const s = { kind: 'movie' as const, q: '', sort: { key: 'added' as const, dir: 'desc' as const }, groupSets: false, missingMode: 'off' as const };
		const url = libraryAddress({ href: 'http://x/library' }, { ...s, filter: { ...noFilter, mine: true } });
		expect(readFilter(url.searchParams).mine).toBe(true);
		expect(libraryAddress(url, { ...s, filter: noFilter }).searchParams.has('mine')).toBe(false);
	});
});
