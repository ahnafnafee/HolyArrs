import { describe, expect, it } from 'vitest';
import { guessFolder } from './folder-guess.ts';

describe('guessFolder', () => {
	it('finds the folders inside one /data mount', () => {
		const roots = ['/data'];
		const here = ['/data', '/data/downloads', '/data/media', '/data/media/movies', '/data/media/tv'];
		expect(guessFolder('movie', here, roots)).toBe('/data/media/movies');
		expect(guessFolder('show', here, roots)).toBe('/data/media/tv');
		expect(guessFolder('music', here, roots)).toBe('');
	});

	it('takes a separate /movies mount when that is all there is', () => {
		expect(guessFolder('movie', ['/movies', '/tv', '/downloads'], ['/movies', '/tv', '/downloads'])).toBe('/movies');
	});

	it('prefers the shared folder over a separate mount', () => {
		const roots = ['/data', '/movies'];
		expect(guessFolder('movie', ['/data', '/movies', '/data/movies', '/data/downloads'], roots)).toBe('/data/movies');
	});

	it('fills nothing when two folders fit equally', () => {
		expect(guessFolder('movie', ['/a', '/b', '/a/movies', '/b/movies'], ['/a', '/b'])).toBe('');
	});

	it('breaks a tie by the downloads folder next to it', () => {
		expect(guessFolder('show', ['/a', '/b', '/a/tv', '/b/tv', '/a/downloads'], ['/a', '/b'])).toBe('/a/tv');
	});

	it('skips a folder another part already uses, and odd input', () => {
		expect(guessFolder('movie', ['/data/media/movies'], ['/data'], ['/data/media/movies'])).toBe('');
		expect(guessFolder('movie', ['', '/', 'C:\\Media\\Movies'], [])).toBe('C:\\Media\\Movies');
		expect(guessFolder('show', [], [])).toBe('');
	});
});
