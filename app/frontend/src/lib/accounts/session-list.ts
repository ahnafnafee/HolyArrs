// Signed-in devices: the session list the account and Users pages show.
import { t } from '#lib/core/i18n/i18n.svelte.ts';

export interface SessionRow {
	id: string;
	device: string;
	created_at: string;
	last_used_at: string;
	expires_at: string;
	current: boolean;
}

/** Puts this device first, then the rest by last use (newest first). */
export function order(rows: SessionRow[]): SessionRow[] {
	return [...rows].sort((a, b) => {
		if (a.current !== b.current) return a.current ? -1 : 1;
		return b.last_used_at.localeCompare(a.last_used_at);
	});
}

/** Counts the sessions that are not this device. */
export function others(rows: SessionRow[]): number {
	return rows.filter((r) => !r.current).length;
}

/** How many sessions a sign-out ended. */
export function endedWords(n: number): string {
	if (n === 0) return t('accounts.sessions.none');
	return n === 1 ? t('accounts.sessions.one') : t('accounts.sessions.many', { n });
}

// The server names a device in English ("Chrome on Linux", accounts/sessions.go deviceName); browser and system names stay as they are.
const deviceKeys: Record<string, string> = { 'Unknown device': 'accounts.sessions.unknownDevice', 'Python script': 'accounts.sessions.pythonScript', 'Go program': 'accounts.sessions.goProgram' };
const nameWord = (s: string) => (deviceKeys[s] ? t(deviceKeys[s]) : s);

/** A session's device line in the app's language. */
export function deviceWords(device: string): string {
	if (deviceKeys[device]) return t(deviceKeys[device]);
	const some = /^A browser on (.+)$/.exec(device);
	if (some) return t('accounts.sessions.browserOn', { system: some[1] });
	const on = /^(.+) on (.+)$/.exec(device);
	return on ? t('accounts.sessions.deviceOn', { browser: nameWord(on[1]), system: on[2] }) : device;
}
