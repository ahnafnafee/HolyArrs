import { describe, expect, it } from 'vitest';
import { bannerLoader } from './banner-load.ts';

// A stand-in server: every ask waits until the test answers it.
function server() {
	const asks: { path: string; signal: AbortSignal; answer: (banner?: string) => void; fail: () => void }[] = [];
	const load = bannerLoader(
		(path, signal) =>
			new Promise((res, rej) => {
				asks.push({ path, signal, answer: (banner) => res({ banner }), fail: () => rej(new Error('no')) });
				signal.addEventListener('abort', () => rej(new Error('aborted')));
			})
	);
	return { asks, load };
}
const turn = () => new Promise((r) => setTimeout(r));

describe('bannerLoader', () => {
	it('knows an answered banner at once, so a rebuilt view does not start blank', async () => {
		const { asks, load } = server();
		expect(load.peek('movie', '1')).toBeNull();
		const got: string[] = [];
		load.want('movie', '1', (b) => got.push(b));
		asks[0].answer('/b.jpg');
		await turn();
		expect(got).toEqual(['/b.jpg']);
		expect(load.peek('movie', '1')).toBe('/b.jpg');
		load.want('movie', '1', (b) => got.push(b));
		expect(asks).toHaveLength(1);
	});

	it('asks once for a title shown twice and keeps asking while one still wants it', async () => {
		const { asks, load } = server();
		const got: string[] = [];
		const drop = load.want('movie', '1', () => got.push('gone'));
		load.want('movie', '1', (b) => got.push(b));
		drop();
		expect(asks).toHaveLength(1);
		expect(asks[0].signal.aborted).toBe(false);
		asks[0].answer('/b.jpg');
		await turn();
		expect(got).toEqual(['/b.jpg']);
	});

	it('leaving the page stops what is running and never sends what was queued', async () => {
		const { asks, load } = server();
		const drops = Array.from({ length: 20 }, (_, i) => load.want('movie', String(i), () => {}));
		expect(asks).toHaveLength(4);
		drops.forEach((d) => d());
		await turn();
		expect(asks).toHaveLength(4);
		expect(asks.every((a) => a.signal.aborted)).toBe(true);
		// Nothing dropped is remembered as "no banner", and all four places are free again.
		expect(load.peek('movie', '0')).toBeNull();
		for (let i = 0; i < 5; i++) load.want('show', String(i), () => {});
		expect(asks).toHaveLength(8);
	});

	it('a failed ask shows the fallback now and is asked again next view', async () => {
		const { asks, load } = server();
		const got: string[] = [];
		load.want('movie', '1', (b) => got.push(b));
		asks[0].fail();
		await turn();
		expect(got).toEqual(['']);
		expect(load.peek('movie', '1')).toBeNull();
		load.want('movie', '1', (b) => got.push(b));
		expect(asks).toHaveLength(2);
	});
});
