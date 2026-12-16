import { describe, expect, it } from 'vitest';
import { blankBody, moveStepBlock, stepBlocks, toggleEqualAbove } from './pick-rules.ts';
import type { PickRulesBody } from './types.ts';

const words = (b: PickRulesBody) => stepBlocks(b).map((x) => x.map((s) => s.quality).join(' '));

describe('equal quality steps', () => {
	it('joins a step to the one above and ends it again', () => {
		const b = blankBody('movie');
		toggleEqualAbove(b, '2160p_bluray');
		toggleEqualAbove(b, '2160p_web');
		expect(words(b)[0]).toBe('2160p_remux 2160p_bluray 2160p_web');
		expect(b.equal_steps).toEqual([['2160p_web', '2160p_bluray', '2160p_remux']]);
		toggleEqualAbove(b, '2160p_bluray');
		expect(b.equal_steps).toEqual([['2160p_web', '2160p_bluray']]);
		toggleEqualAbove(b, '2160p_web');
		expect(b).not.toHaveProperty('equal_steps');
		expect(b.steps).toEqual(blankBody('movie').steps);
	});

	it('keeps two groups apart and moves a group as one', () => {
		const b = blankBody('movie');
		for (const q of ['2160p_bluray', '2160p_web', '1080p_bluray', '1080p_web']) toggleEqualAbove(b, q);
		expect(b.equal_steps).toHaveLength(2);
		moveStepBlock(b, '1080p_web', 1);
		expect(words(b).slice(0, 2)).toEqual(['1080p_remux 1080p_bluray 1080p_web', '2160p_remux 2160p_bluray 2160p_web']);
	});

	it('shows a group whose steps sit apart, without changing the body until edited', () => {
		const b = { ...blankBody('movie'), equal_steps: [['720p_web', '1080p_web'], ['1080p_web', '720p_tv']] };
		const before = JSON.stringify(b);
		expect(words(b)).toContain('1080p_web 720p_web 720p_tv');
		expect(JSON.stringify(b)).toBe(before);
	});
});
