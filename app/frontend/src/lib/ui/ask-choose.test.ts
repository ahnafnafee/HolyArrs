import { describe, expect, it } from 'vitest';
import { answer, ask, asking, choose } from './ask.svelte.ts';

// a question whose second button is an action of its own (the show switch's Restore partly kept).
describe('choose', () => {
	it('tells the second button from closing', async () => {
		const a = choose('Leave?', { yes: 'Continue', no: 'Restore' });
		expect(asking.now?.no).toBe('Restore');
		expect(asking.now?.center).toBeUndefined();
		answer(false);
		expect(await a).toBe(false);
		const b = choose('Leave?', { center: true });
		expect(asking.now?.center).toBe(true);
		answer(null);
		expect(await b).toBe(null);
	});
	it('leaves ask as a plain yes or no', async () => {
		const c = ask('Sure?');
		answer(null);
		expect(await c).toBe(false);
	});
});
