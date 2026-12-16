import { describe, expect, it } from 'vitest';
import { permNeeds, tickPerm } from './perm-ticks.ts';

describe('tickPerm', () => {
	it('ticks a plain permission on its own', () => {
		expect(tickPerm(['ask'], 'ask_four_k', true)).toEqual(['ask', 'ask_four_k']);
		expect(tickPerm(['ask', 'ask_four_k'], 'ask_four_k', true)).toEqual(['ask', 'ask_four_k']);
	});
	it('4K auto-approve brings Request 4K and auto-approve with it', () => {
		expect(tickPerm(['ask'], 'auto_approve_four_k', true).sort()).toEqual(['ask', 'ask_four_k', 'auto_approve', 'auto_approve_four_k', 'auto_approve_shows']);
	});
	it('unticking Request 4K or auto-approve drops 4K auto-approve', () => {
		const all = ['ask', 'ask_four_k', 'auto_approve', 'auto_approve_four_k'] as const;
		expect(tickPerm([...all], 'ask_four_k', false)).toEqual(['ask', 'auto_approve']);
		expect(tickPerm([...all], 'auto_approve', false)).toEqual(['ask', 'ask_four_k']);
	});
});

describe('permNeeds', () => {
	it('names what 4K auto-approve still needs, in screen order', () => {
		expect(permNeeds(['ask'], 'auto_approve_four_k')).toEqual(['ask_four_k', 'auto_approve', 'auto_approve_shows']);
		expect(permNeeds(['ask', 'auto_approve'], 'auto_approve_four_k')).toEqual(['ask_four_k']);
		expect(permNeeds(['ask', 'ask_four_k'], 'auto_approve_four_k')).toEqual(['auto_approve', 'auto_approve_shows']);
		expect(permNeeds(['ask', 'ask_four_k', 'auto_approve'], 'auto_approve_four_k')).toEqual([]);
	});
	it('other permissions need nothing', () => {
		expect(permNeeds([], 'ask_four_k')).toEqual([]);
		expect(permNeeds([], 'auto_approve')).toEqual([]);
	});
});
