import { describe, expect, it } from 'vitest';
import { activateLabel, activateURL, showTraktCard, type MyTrakt } from './trakt.ts';

const base: MyTrakt = { allowed: true, client_id: true, signed_in: false, waiting: false, on: false };

describe('My account Trakt card', () => {
	it('shows only to allowed people once the owner added a Trakt app', () => {
		expect(showTraktCard(base)).toBe(true);
		expect(showTraktCard(null)).toBe(false);
		expect(showTraktCard({ ...base, allowed: false })).toBe(false);
		expect(showTraktCard({ ...base, client_id: false })).toBe(false);
	});
	it('sends people only to Trakt to type the code', () => {
		expect(activateURL('https://trakt.tv/activate')).toBe('https://trakt.tv/activate');
		expect(activateURL('https://evil.example/activate')).toBe('https://trakt.tv/activate');
		expect(activateLabel('https://trakt.tv/activate')).toBe('trakt.tv/activate');
	});
});
