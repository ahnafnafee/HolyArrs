import { bannerWords, candidateLine, findMatches, type Match } from './matches.ts';
import { describe, expect, it } from 'vitest';

describe('Confirm match words', () => {
	it('counts the downloads waiting, torrent or Usenet', () => {
		expect(bannerWords(0)).toBe('');
		expect(bannerWords(1)).toBe('1 download needs a match');
		expect(bannerWords(4)).toBe('4 downloads need a match');
	});
	it('names a choice by kind and year', () => {
		expect(candidateLine({ kind: 'movie', year: 2023 })).toBe('Movie · 2023');
		expect(candidateLine({ kind: 'show' })).toBe('TV show');
	});
	it('finds a row anywhere in a long list by part of its name', () => {
		const list = Array.from({ length: 4871 }, (_, i) => ({ id: i, name: `Some.Movie.${i}.1080p.WEB-DL` }) as Match);
		list.push({ id: 9999, name: 'Zoë_the-Last.S01E02' } as Match);
		expect(findMatches(list, 'last zoë').map((m) => m.id)).toEqual([9999]);
		expect(findMatches(list, 'movie 4870 web dl').map((m) => m.id)).toEqual([4870]);
		expect(findMatches(list, 'nothing like it')).toEqual([]);
		expect(findMatches(list, ' . ')).toBe(list);
	});
});
