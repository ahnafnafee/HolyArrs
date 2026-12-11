import { describe, expect, it, vi } from 'vitest';
import { pinned } from './attention-alerts.ts';

const put = vi.fn(async () => ({}));
const recheck = vi.fn(async () => {});
vi.mock('../core/api.ts', () => ({ api: { put: (...a: unknown[]) => put(...(a as [])) }, message: (e: unknown) => String(e) }));
vi.mock('./settings-status.svelte.ts', () => ({ recheckSettingsStatus: (...a: unknown[]) => recheck(...(a as [])) }));
const { markCopiesExpected } = await import('./copies-expected.ts');
const { toasts } = await import('../core/toasts.svelte.ts');

describe('pressing Copying is expected', () => {
	it('turns the folder switch on, re-checks, and Undo turns it back off', async () => {
		const push = vi.spyOn(toasts, 'push');
		const onundo = vi.fn();
		await markCopiesExpected(7, onundo);
		expect(put).toHaveBeenLastCalledWith('/library-folders/7', { copies_expected: true });
		expect(recheck).toHaveBeenLastCalledWith('library_folder');
		const opts = push.mock.calls.at(-1)?.[2] as { action: { label: string; run: () => void } };
		expect(push.mock.calls.at(-1)?.[1]).toBe('ok');
		expect(opts.action.label).toBe('Undo');
		opts.action.run();
		await vi.waitFor(() => expect(put).toHaveBeenLastCalledWith('/library-folders/7', { copies_expected: false }));
		await vi.waitFor(() => expect(recheck).toHaveBeenCalledTimes(2));
		await vi.waitFor(() => expect(onundo).toHaveBeenCalledOnce());
	});

	it('shows the save error and no Undo when saving fails', async () => {
		const push = vi.spyOn(toasts, 'push');
		put.mockRejectedValueOnce(new Error('403'));
		await markCopiesExpected(7);
		expect(push.mock.calls.at(-1)?.[1]).toBe('fail');
		expect(push.mock.calls.at(-1)?.[2]).not.toHaveProperty('action');
	});
});
import { fromServer } from './settings-status.ts';
import { buildRows } from '../health/rows.ts';

const page = '/settings/library-folders';
const pages = [{ href: page, label: 'Library folders' }];

describe('Copying is expected on the hardlink warning', () => {
	it('is offered on the card of the folder the server names, beside the link', () => {
		const a = fromServer({ items: [{ group: 'library', page, text: '/media/tv: copied', severity: 'warning' }, { group: 'library', page, text: '/media/tv: low', severity: 'warning' }], unset: {}, known: [], no_hardlink: { '/media/tv: copied': 3 } });
		const [copied, low] = pinned(a.items, pages);
		expect(copied.run).toMatchObject({ label: 'Copying is expected', beside: true });
		expect(low.run).toBeUndefined();
	});

	it('is offered on the Health row of that warning only', () => {
		const check = (id: number, kind: 'library_folder' | 'disk_space', state: 'ok' | 'warning' | 'error') => ({ id, key: `${kind}:${id}`, kind, subject: '/m', state, message: 'x', since: '', checked_at: '' });
		const rows = buildRows({ checks: [check(3, 'library_folder', 'warning'), check(4, 'library_folder', 'error'), check(5, 'disk_space', 'warning'), check(6, 'library_folder', 'ok')] });
		expect(rows.map((r) => r.copies)).toEqual([3, undefined, undefined, undefined]);
	});
});
