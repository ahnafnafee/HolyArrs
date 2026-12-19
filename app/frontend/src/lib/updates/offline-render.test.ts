import { render } from 'svelte/server';
import { describe, expect, it, vi } from 'vitest';

vi.mock('$app/state', () => ({ page: { url: new URL('http://x/health') } }));
import Updates from './Updates.svelte';
import RefreshButton from '../plugins/RefreshButton.svelte';
import type { UpdateInfo } from '../core/types.ts';

// Offline mode (HOLYARRS_OFFLINE=on): the buttons that would call HolyArrs are off and say why, and Status shows a read-only line for each part.
describe('offline mode', () => {
	const upd = (over: Partial<UpdateInfo> = {}): UpdateInfo => ({
		on: false, feed: '', newer: false, version: '1.4.5', offline: true,
		outside: { offline: true, metadata: 'offline', addon_updates: 'offline', update_check: 'offline' },
		...over
	});
	const props = (u: UpdateInfo) => ({ upd: u, docker: true, reader: undefined, canAct: true, onupd: () => {} });

	it('turns Check now off with the note', () => {
		const { body } = render(Updates, { props: props(upd()) });
		expect(body).toMatch(/<button[^>]*disabled[^>]*title="Offline mode is on"[^>]*data-testid="update-check-offline"/);
		expect(body).toContain('Offline mode is on');
	});

	it('shows one read-only line each for Metadata, Add-on updates and App update checks', () => {
		const { body } = render(Updates, { props: props(upd()) });
		for (const id of ['metadata', 'addons', 'app']) expect(body).toMatch(new RegExp(`data-testid="outside-${id}" data-state="offline"`));
		expect(body.match(/Off: offline mode/g)?.length).toBe(3);
		expect(body).not.toMatch(/data-testid="status-outside"[\s\S]*<input/);
	});

	it('says on and off when offline mode is off', () => {
		const { body } = render(Updates, { props: props(upd({ on: true, offline: false, outside: { offline: false, metadata: 'off', addon_updates: 'on', update_check: 'on' } })) });
		expect(body).toMatch(/data-testid="outside-metadata" data-state="off"/);
		expect(body).toMatch(/data-testid="outside-addons" data-state="on"/);
		expect(body).not.toContain('update-check-offline');
	});

	it('turns Refresh on Add-ons off with the note', () => {
		const off = render(RefreshButton, { props: { onlist: () => {}, offline: true } }).body;
		expect(off).toMatch(/<(button|a)[^>]*aria-label="[^"]*: Offline mode is on"[^>]*disabled/);
		const on = render(RefreshButton, { props: { onlist: () => {} } }).body;
		expect(on).not.toContain('Offline mode is on');
	});

	it('turns Install and Update on Themes off with the note', async () => {
		const packs = [
			{ id: 'a', name: 'Dusk', state: 'available', version: '1.0.0' },
			{ id: 'b', name: 'Dawn', state: 'installed', version: '1.1.0', installed: '1.0.0', update: true }
		];
		const store = new Map([['holyarrs.theme-packs', JSON.stringify({ list: { packs, offline: true }, packs: [] })]]);
		vi.stubGlobal('localStorage', { getItem: (k: string) => store.get(k) ?? null, setItem: () => {}, removeItem: () => {} });
		const { session } = await import('../core/session.svelte.ts');
		session.s.role = 'owner';
		const ThemeHub = (await import('../plugins/ThemeHub.svelte')).default;
		const { body } = render(ThemeHub);
		vi.unstubAllGlobals();
		expect(body).toMatch(/<button[^>]*disabled[^>]*title="Offline mode is on"[^>]*data-testid="theme-card-install"/);
		expect(body).toMatch(/<button[^>]*disabled[^>]*title="Offline mode is on"[^>]*data-testid="theme-card-update"/);
	}, 60_000);
});
