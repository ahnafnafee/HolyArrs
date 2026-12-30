import { expect, it } from 'vitest';
import { theirContact, themeModes } from './view.ts';

// The sun and moon mark in a theme's window: a theme whose file is not known yet has no mark, not "dark only" (#3167).
it('says which modes a theme has, and nothing when they are not known', () => {
	const c = { bg: '#000000' };
	expect([{ light: c, dark: c }, { dark: c }, { light: c }, {}, undefined].map(themeModes)).toEqual(['both', 'dark', 'light', undefined, undefined]);
});

// Somebody else's theme never sends people to us; their own address and links stay (#3174).
it("keeps a maker's own contact and drops one that leads to HolyArrs", () => {
	for (const ours of ['support@holyarrs.com', 'a@mail.HolyArrs.com', 'support@holyarrs.com.', 'https://holyarrs.com', 'https://docs.holyarrs.com/x', 'https://x@holyarrs.com/', 'https://github.com/HolyArrs', 'https://github.com/holyarrs/HolyArrs']) expect(theirContact(ours), ours).toBe('');
	for (const own of ['jane@example.com', 'jane@holyarrs.example.com', 'https://github.com/jane/holyarrs-theme', 'https://example.com/holyarrs.com']) expect(theirContact(own), own).toBe(own);
	expect(theirContact(undefined)).toBe('');
});
