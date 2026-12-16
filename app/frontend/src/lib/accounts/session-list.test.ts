import { deviceWords, endedWords, order, others, type SessionRow } from './session-list.ts';
import en from '../core/i18n/messages/en/accounts.json';
import { lang } from '../core/i18n/i18n.svelte.ts';
import { afterEach, describe, expect, it } from 'vitest';

const row = (id: string, last: string, current = false): SessionRow => ({
	id,
	device: 'Firefox on Windows',
	created_at: '2026-10-01T00:00:00Z',
	last_used_at: last,
	expires_at: '2026-11-01T00:00:00Z',
	current
});

describe('sessions', () => {
	it('puts this device first, then newest use', () => {
		const got = order([row('a', '2026-10-02T00:00:00Z'), row('b', '2026-10-03T00:00:00Z'), row('c', '2026-10-01T00:00:00Z', true)]);
		expect(got.map((r) => r.id)).toEqual(['c', 'b', 'a']);
	});
	it('counts the other devices', () => {
		expect(others([row('a', 'x', true), row('b', 'y')])).toBe(1);
		expect(others([])).toBe(0);
	});
	it('says what a sign-out did', () => {
		expect(endedWords(0)).toBe('No other devices were signed in.');
		expect(endedWords(1)).toBe('Signed out 1 device.');
		expect(endedWords(3)).toBe('Signed out 3 devices.');
	});
});

// #2053: the server names a device in English.
describe('device line', () => {
	const start = { value: lang.value, words: lang.words };
	afterEach(() => Object.assign(lang, start));
	it('reads as the server wrote it in English', () => {
		for (const d of ['Chrome on Linux', 'A browser on Mac', 'Unknown device', 'Python script', 'Go program on Linux', 'curl']) expect(deviceWords(d)).toBe(d);
	});
	it('reads in the picked language', () => {
		lang.value = 'es';
		lang.words = { ...(en as Record<string, string>), 'accounts.sessions.deviceOn': '{browser} en {system}', 'accounts.sessions.browserOn': 'Un navegador en {system}', 'accounts.sessions.unknownDevice': 'Dispositivo desconocido' };
		expect(deviceWords('Chrome on Linux')).toBe('Chrome en Linux');
		expect(deviceWords('A browser on Mac')).toBe('Un navegador en Mac');
		expect(deviceWords('Unknown device')).toBe('Dispositivo desconocido');
	});
});
