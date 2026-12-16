import { describe, expect, it } from 'vitest';
import { activateLabel, activateURL, showSimklCard } from './simkl.ts';

describe('My account Simkl card', () => {
	it('shows only to allowed people once the owner added a Simkl app', () => {
		const base = { allowed: true, client_id: true, signed_in: false, waiting: false, on: false };
		expect(showSimklCard(base)).toBe(true);
		expect(showSimklCard({ ...base, allowed: false })).toBe(false);
		expect(showSimklCard({ ...base, client_id: false })).toBe(false);
		expect(showSimklCard(null)).toBe(false);
	});
	it("sends people only to Simkl's own address", () => {
		expect(activateURL('https://simkl.com/pin/')).toBe('https://simkl.com/pin/');
		expect(activateURL('https://evil.example/pin')).toBe('https://simkl.com/pin');
		expect(activateLabel('')).toBe('simkl.com/pin');
	});
});
