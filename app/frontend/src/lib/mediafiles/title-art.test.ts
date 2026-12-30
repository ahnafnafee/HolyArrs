import { beforeEach, describe, expect, it, vi } from 'vitest';

let fail = false;
let gate: Promise<void> | null = null;
const get = vi.fn(async (path: string) => {
	if (gate) await gate;
	if (fail) throw new Error('offline');
	if (path === '/titles?brief=1') return { titles: [50, 51].map((id) => ({ id, artwork: [`/whole/${id}.jpg`] })) };
	const ids = (new URL(path, 'http://x').searchParams.get('ids') ?? '').split(',').filter(Boolean).map(Number);
	return { titles: ids.filter((id) => id !== 9).map((id) => ({ id, artwork: id === 8 ? [] : [`/art/${id}.jpg`] })) };
});
vi.mock('../core/api.ts', () => ({ api: { get: (path: string) => get(path) } }));
const { titleArt, titleArtOf } = await import('./title-art.ts');

beforeEach(() => {
	get.mockClear();
	fail = false;
	gate = null;
	vi.useRealTimers();
});

describe('posters by id', () => {
	it('asks for the given titles only, once each, and keeps them for a minute', async () => {
		vi.useFakeTimers({ now: 1_000_000, toFake: ['Date'] });
		const first = await titleArtOf([1, 2, 2, 8, 9]);
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=1,2,8,9']);
		expect([...first]).toEqual([
			[1, '/art/1.jpg'],
			[2, '/art/2.jpg']
		]);
		get.mockClear();
		const again = await titleArtOf([2, 3, 8, 9]);
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=3']);
		expect([...again]).toEqual([
			[2, '/art/2.jpg'],
			[3, '/art/3.jpg']
		]);
		get.mockClear();
		vi.setSystemTime(1_000_000 + 61_000);
		await titleArtOf([1]);
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=1']);
	});

	it('sends no request for no rows and splits a long list', async () => {
		expect([...(await titleArtOf([]))]).toEqual([]);
		expect(get).not.toHaveBeenCalled();
		const ids = Array.from({ length: 501 }, (_, i) => 1000 + i);
		await titleArtOf(ids);
		expect(get.mock.calls.map((c) => (c[0] as string).split(',').length)).toEqual([500, 1]);
	});

	it('waits for a read on the way instead of asking for the same titles again', async () => {
		let open = () => {};
		gate = new Promise((r) => (open = r));
		const first = titleArtOf([40, 41]);
		const second = titleArtOf([41, 42]);
		await Promise.resolve();
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=40,41', '/titles?brief=1&ids=42']);
		open();
		expect([...(await second)]).toEqual([
			[41, '/art/41.jpg'],
			[42, '/art/42.jpg']
		]);
		expect([...(await first)].length).toBe(2);
		expect(get).toHaveBeenCalledTimes(2);
	});

	it('answers what is still kept when the read fails', async () => {
		vi.useFakeTimers({ now: 5_000_000, toFake: ['Date'] });
		await titleArtOf([20]);
		fail = true;
		const told = vi.fn();
		expect([...(await titleArtOf([20, 21], told))]).toEqual([[20, '/art/20.jpg']]);
		expect(told).toHaveBeenCalledOnce();
		fail = false;
		await titleArtOf([20, 21], told);
		expect(told).toHaveBeenCalledOnce();
	});

	it('asks again past the keep and answers the old poster if that read fails', async () => {
		const start = Date.now() + 10_000_000;
		vi.useFakeTimers({ now: start, toFake: ['Date'] });
		await titleArtOf([30, 31]);
		vi.setSystemTime(start + 61_000);
		fail = true;
		get.mockClear();
		expect([...(await titleArtOf([30, 31]))]).toEqual([
			[30, '/art/30.jpg'],
			[31, '/art/31.jpg']
		]);
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=30,31']);
	});

	it('lets go of titles past their keep that were not asked for', async () => {
		const start = Date.now() + 20_000_000;
		vi.useFakeTimers({ now: start, toFake: ['Date'] });
		await titleArtOf([32, 33]);
		vi.setSystemTime(start + 61_000);
		fail = true;
		expect([...(await titleArtOf([32]))]).toEqual([[32, '/art/32.jpg']]);
		expect([...(await titleArtOf([33]))]).toEqual([]);
	});

	it('takes posters from a fresh whole list without asking by id', async () => {
		const start = Date.now() + 30_000_000;
		vi.useFakeTimers({ now: start, toFake: ['Date'] });
		await titleArt();
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1']);
		get.mockClear();
		expect([...(await titleArtOf([50, 51]))]).toEqual([
			[50, '/whole/50.jpg'],
			[51, '/whole/51.jpg']
		]);
		expect(get).not.toHaveBeenCalled();
		vi.setSystemTime(start + 61_000);
		await titleArtOf([50]);
		expect(get.mock.calls.map((c) => c[0])).toEqual(['/titles?brief=1&ids=50']);
	});
});
