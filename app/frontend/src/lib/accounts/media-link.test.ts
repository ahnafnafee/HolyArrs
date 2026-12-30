import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { accountChoice, isPluginLink, isServerLink, linkWord, ownerServerChoice, ownerServerNote } from './media-link.ts';

const mine = readFileSync(new URL('./MediaServerLink.svelte', import.meta.url), 'utf8');
const picker = readFileSync(new URL('./UserMediaLink.svelte', import.meta.url), 'utf8');
const t = (key: string, vars?: Record<string, string | number>) => key + (vars ? ` ${vars.name}` : '');

describe('My account: Link my Jellyfin or Emby account', () => {
	it('puts the server buttons under the words on a phone', () => {
		expect(mine).toMatch(/@media \(max-width: 600px\)[^}]*\.srow[^}]*grid-template-columns: minmax\(0, 1fr\)/);
	});
	it('says Change on a server the person already linked', () => {
		expect(mine).toMatch(/linkOf\(s\.kind\) \? t\('accounts\.account\.change'\) : t\('accounts\.security\.link'\)/);
	});
});

describe('accountChoice', () => {
	it('offers a free account and the one this person already has', () => {
		expect(accountChoice({ id: 'a', name: 'Mum' }, 4, t)).toEqual({ label: 'Mum', taken: false });
		expect(accountChoice({ id: 'a', name: 'Mum', taken_by: 4, taken_name: 'ana' }, 4, t)).toEqual({ label: 'Mum', taken: false });
	});
	it('marks an account linked to someone else as taken, with their name', () => {
		expect(accountChoice({ id: 'k', name: 'Kid', taken_by: 9, taken_name: 'leo' }, 4, t)).toEqual({ label: 'Kid · settings.users.accountLinked leo', taken: true });
	});
});

describe('server links', () => {
	it('takes plugin links next to Jellyfin, Emby and Silo', () => {
		expect(['jellyfin', 'emby', 'silo', 'plugin:tofa', 'plex', 'plugin:', 'google'].map(isServerLink)).toEqual([true, true, true, true, false, false, false]);
		expect(isPluginLink('plugin:tofa')).toBe(true);
	});
	it('names a plugin link by the plugin', () => {
		expect([linkWord('emby'), linkWord('silo'), linkWord('jellyfin'), linkWord('plugin:tofa')]).toEqual(['Emby', 'Silo', 'Jellyfin', 'tofa']);
	});
	it('never offers a password sign-in for a plugin server', () => {
		expect(mine).toMatch(/kind !== 'plugin'/);
	});
});

// #2535: Kodi has one profile; the picker lists it as the owner's, never pickable.
describe('owner servers', () => {
	const kodi = { id: 9, name: 'CoreELEC', kind: 'kodi', account: 'Master user' };
	const tv = (key: string, vars?: Record<string, string | number>) => key + (vars ? ` ${vars.servers}` : '');
	it('names the profile, or the server when Kodi gave none', () => {
		expect(ownerServerChoice(kodi, t)).toBe('Master user · settings.users.ownerServerChoice');
		expect(ownerServerChoice({ ...kodi, account: '' }, t)).toBe('CoreELEC · settings.users.ownerServerChoice');
	});
	it('tells the owner it already counts for them, and anyone else that it cannot be theirs', () => {
		expect(ownerServerNote([kodi], true, tv)).toBe('settings.users.ownerServerYours CoreELEC');
		expect(ownerServerNote([kodi, { ...kodi, id: 10, name: 'Bedroom' }], false, tv)).toBe('settings.users.ownerServerOthers CoreELEC, Bedroom');
	});
	it('says a server error in words, not "Something went wrong", and hides Link when only Kodi is there', () => {
		expect(picker).not.toMatch(/message\(s\.error\)/);
		expect(picker).toMatch(/serverWords\(e\)/);
		expect(picker).toMatch(/\{#if pickable \|\| !owners\.length\}<Button/);
	});
});
