import { describe, expect, it } from 'vitest';
import { offersBoth } from './person-qualities.ts';

describe('offersBoth', () => {
	it('shows the switch once the 4K copy is set up', () => {
		expect(offersBoth([{ id: 'standard', ready: true }, { id: '4k', ready: true }], false)).toBe(true);
	});
	it('hides it while 4K is not set up', () => {
		expect(offersBoth([{ id: 'standard', ready: true }, { id: '4k', ready: false }], false)).toBe(false);
		expect(offersBoth([{ id: 'standard', ready: true }], undefined)).toBe(false);
	});
	it('keeps a saved switch visible so it can be turned off', () => {
		expect(offersBoth([{ id: 'standard', ready: true }], true)).toBe(true);
	});
});
