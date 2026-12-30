import { describe, expect, it, vi } from 'vitest';
import { api, ApiError } from '#lib/core/api.ts';
import { ask } from '#lib/ui/ask.svelte.ts';
import { canRemove, removeCopy, removeQuestion, stopDelete, stopItems } from './version-stop.ts';
import type { VersionView } from '#lib/core/types.ts';

vi.mock('#lib/core/api.ts', () => {
	class ApiError extends Error {
		constructor(message: string, public status: number, public body: Record<string, unknown> = {}) { super(message); }
	}
	return { ApiError, api: { post: vi.fn(), put: vi.fn(), del: vi.fn() }, message: () => '' };
});
vi.mock('#lib/ui/ask.svelte.ts', () => ({ ask: vi.fn(async () => true) }));

const version = (keep: boolean, look_only = false) => ({ id: 2, label: '4K', keep_up_to_date: keep, look_only }) as VersionView;
const icons = (v: VersionView, opts: { show?: boolean; hasFiles?: boolean }) => stopItems(1, v, opts, () => {}).map((i) => ('icon' in i ? i.icon : undefined));

describe('stopping one copy', () => {
	it('offers to stop a kept copy, and to delete its files when it has some', () => {
		expect(icons(version(true), {})).toEqual(['pause']);
		expect(icons(version(true), { hasFiles: true })).toEqual(['pause', 'trash']);
	});

	it('offers to keep a stopped movie copy again', () => {
		expect(icons(version(false), {})).toEqual(['bell']);
	});

	it('still offers to stop a stopped show copy, whose own kept episodes may be on', () => {
		expect(icons(version(false), { show: true })).toEqual(['bell', 'pause']);
	});

	it('never keeps or deletes in a look-only folder', () => {
		expect(icons(version(false, true), { hasFiles: true })).toEqual([]);
	});
});

describe('delete on a copy with no files', () => {
	it('asks the plain stop instead, and deletes nothing', async () => {
		vi.mocked(api.post).mockResolvedValue({ held: [], kept: [] });
		await stopDelete(1, version(true), () => {});
		expect(ask).toHaveBeenCalledTimes(1);
		expect(vi.mocked(api.post).mock.calls.at(-1)).toEqual(['/titles/1/delete', { version_id: 2, apply: true }]);
	});
});

describe('delete on a protected copy', () => {
	it('asks about the protection, then plans again with the yes', async () => {
		vi.mocked(ask).mockReset().mockResolvedValue(true);
		vi.mocked(api.post).mockReset()
			.mockResolvedValueOnce({ held: [], kept: [{ why: 'protected', reason: 'protected' }] })
			.mockResolvedValueOnce({ held: [{}], kept: [] })
			.mockResolvedValueOnce({});
		await stopDelete(1, version(true), () => {});
		expect(ask).toHaveBeenCalledTimes(2);
		expect(vi.mocked(api.post).mock.calls.at(-1)).toEqual(['/titles/1/delete', { version_id: 2, delete_files: true, acknowledge_protection: true, apply: true }]);
	});
});

describe('removing a copy whose files wait in Recently deleted', () => {
	it('asks first, and drops them only on a yes', async () => {
		vi.mocked(ask).mockClear().mockResolvedValueOnce(false);
		vi.mocked(api.del).mockReset().mockRejectedValueOnce(new ApiError('held', 409, { held: 3 }));
		expect(await removeCopy(1, version(false))).toBe(false);
		expect(api.del).toHaveBeenCalledTimes(1);

		vi.mocked(api.del).mockRejectedValueOnce(new ApiError('held', 409, { held: 3 })).mockResolvedValueOnce(undefined);
		expect(await removeCopy(1, version(false))).toBe(true);
		expect(vi.mocked(api.del).mock.calls.at(-1)).toEqual(['/titles/1/versions/2?held=drop']);
	});

	it('passes any other refusal on', async () => {
		vi.mocked(api.del).mockReset().mockRejectedValueOnce(new ApiError('busy', 409, {}));
		await expect(removeCopy(1, version(false))).rejects.toThrow('busy');
	});
});

describe('removing the main copy', () => {
	const main = { id: 1, label: 'Main', main: true } as VersionView;
	const others = [{ id: 2, label: 'HD' }, { id: 3, label: '4K' }] as VersionView[];

	it('is offered only when the server names the Version that takes over', () => {
		expect(canRemove(main)).toBe(false);
		expect(canRemove({ ...main, hands_main_to: 3 })).toBe(true);
		expect(canRemove({ ...main, main: false })).toBe(true);
	});

	it('says which Version becomes main, and nothing for another copy', () => {
		const v = { ...main, hands_main_to: 3 };
		expect(removeQuestion('Remove?', v, [v, ...others])).toBe('Remove? 4K becomes the main Version.');
		expect(removeQuestion('Remove?', others[0], [v, ...others])).toBe('Remove?');
	});
});
