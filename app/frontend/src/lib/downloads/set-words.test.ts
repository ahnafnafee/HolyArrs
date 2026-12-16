import { describe, expect, it } from 'vitest';
import { editedLine, editedName } from './set-words.ts';

const set = (kinds: string[], allowed: string[], stops_at: string, steps_edited = true) => ({ name: 'Standard', kinds, allowed, stops_at, steps_edited });

describe('words for an edited ready-made set', () => {
	it('leaves a set as shipped to its own words', () => {
		const s = set(['movie'], ['720p_tv', '720p_web'], '720p_web', false);
		expect(editedLine(s)).toBeUndefined();
		expect(editedName(s)).toBe('Standard');
	});
	it('reads steps next to each other as one range', () => {
		expect(editedLine(set(['movie', 'show'], ['720p_tv', '720p_web', '720p_bluray', '1080p_tv'], '720p_web'))).toBe('Edited: 720p TV to 1080p TV. Good enough at 720p web');
	});
	it('shows a gap instead of hiding it in the range', () => {
		expect(editedLine(set(['movie'], ['720p_tv', '720p_web', '2160p_web'], '2160p_web'))).toBe('Edited: 720p TV to 720p web · 4K web (2160p). Good enough at 4K web (2160p)');
	});
	it('says only for one step', () => {
		expect(editedLine(set(['music'], ['lossy_low'], 'lossy_low'))).toBe('Edited: only Lossy, under 192 kbps');
	});
	it('marks the name', () => {
		expect(editedName(set(['movie'], ['720p_tv'], '720p_tv'))).toBe('Standard, edited');
	});
	it('copes with an older server that sends no steps', () => {
		expect(editedLine({ kinds: ['movie'] })).toBeUndefined();
	});
});
