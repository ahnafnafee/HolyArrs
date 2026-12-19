import { describe, expect, it, vi } from 'vitest';
import { keptRead } from './calendar-titles.ts';

describe('keptRead', () => {
	it('reads once while nothing changed, so more dates do not read the Library again', async () => {
		const read = vi.fn(async () => [1]);
		const get = keptRead(read, () => 0, 60_000, () => 0);
		for (let i = 0; i < 9; i++) expect(await get(false)).toEqual([1]);
		expect(read).toHaveBeenCalledTimes(1);
	});

	it('reads again on news, after a change, and once the list is old', async () => {
		let stamp = 0, now = 0;
		const read = vi.fn(async () => []);
		const get = keptRead(read, () => stamp, 60_000, () => now);
		await get(false);
		await get(true);
		stamp = 1;
		await get(false);
		now = 60_001;
		await get(false);
		expect(read).toHaveBeenCalledTimes(4);
	});

	it('does not keep a failed read', async () => {
		const read = vi.fn().mockRejectedValueOnce(new Error('down')).mockResolvedValue([2]);
		const get = keptRead<number[]>(read, () => 0, 60_000, () => 0);
		await expect(get(false)).rejects.toThrow('down');
		expect(await get(false)).toEqual([2]);
	});
});
