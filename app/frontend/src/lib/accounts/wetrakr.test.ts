import { describe, expect, it } from 'vitest';
import { showWetrakrCard, wetrakrURL, type MyWetrakr } from './wetrakr.ts';

const me: MyWetrakr = { allowed: true, on: true, signed_in: false, waiting: false, movies: false, shows: false, add: false, items: [] };

describe('WeTrakr card', () => {
	it('shows once the owner added a key, and to sign out of an old sign-in', () => {
		expect(showWetrakrCard(null)).toBe(false);
		expect(showWetrakrCard(me)).toBe(true);
		expect(showWetrakrCard({ ...me, on: false })).toBe(false);
		expect(showWetrakrCard({ ...me, on: false, signed_in: true })).toBe(true);
		expect(showWetrakrCard({ ...me, allowed: false })).toBe(false);
	});

	it('only sends people to WeTrakr to type the code', () => {
		expect(wetrakrURL('https://wetrakr.com/activate?code=ABC')).toBe('https://wetrakr.com/activate?code=ABC');
		expect(wetrakrURL('https://wetrakr.com.evil.test/activate')).toBe('https://wetrakr.com/activate');
		expect(wetrakrURL('javascript:alert(1)')).toBe('https://wetrakr.com/activate');
	});
});
