import { describe, expect, it } from 'vitest';
import { setLine, setWord } from './rules-words.ts';

const set = (name: string, allowed: string[], stops_at: string, steps_edited = true) => ({ name, kinds: ['music'], allowed, stops_at, steps_edited });

describe('ready-made music sets', () => {
	it('keeps the usual words for a set as shipped', () => {
		const s = set('Lossless first', ['lossy_high', 'lossless', 'lossless_hires'], 'lossless', false);
		expect([setWord(s), setLine(s)]).toEqual(['Lossless', 'FLAC, MP3 320 until found']);
	});
	it('does not say Lossless or FLAC once lossless is off (the report)', () => {
		const s = set('Lossless first', ['lossy_low', 'lossy_mid', 'lossy_high'], 'lossy_low');
		expect(setWord(s)).toBe('Lossy, edited');
		expect(setLine(s)).toBe('Edited: Lossy, under 192 kbps to Lossy at its best (MP3 320 or V0). Good enough at Lossy, under 192 kbps');
	});
	it('does not say Lossless when the set stops at a lossy copy', () => {
		expect(setWord(set('Lossless first', ['lossy_high', 'lossless'], 'lossy_high'))).toBe('Any, edited');
	});
	it('does not say Lossless when a lossy step was moved above it', () => {
		expect(setWord(set('Lossless first', ['lossless', 'lossy_high'], 'lossless'))).toBe('Any, edited');
	});
	it('keeps the word while it still fits, and the line says what changed', () => {
		const s = set('Lossless first', ['lossless', 'lossless_hires'], 'lossless_hires');
		expect(setWord(s)).toBe('Lossless');
		expect(setLine(s)).toBe('Edited: Lossless (CD quality) to Lossless hi-res. Good enough at Lossless hi-res');
	});
	it('does not say Lossy once a set takes lossless, nor Any once it takes only one sort', () => {
		expect(setWord(set('Lossy 320 or V0', ['lossy_high', 'lossless'], 'lossy_high'))).toBe('Any, edited');
		expect(setWord(set('Any music', ['lossless'], 'lossless'))).toBe('Lossless, edited');
		expect(setWord(set('Any music', ['lossy_high'], 'lossy_high'))).toBe('Lossy, edited');
	});
});
