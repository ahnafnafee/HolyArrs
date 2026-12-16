import { describe, expect, it, vi } from 'vitest';
import { ApiError, READ_WAIT, createClient, isIncomplete, isSourceOff, keepFor, message } from './api.ts';
import { appLanguage } from './i18n/i18n.svelte.ts';

function reply(status: number, body?: unknown, headers: Record<string, string> = {}) {
	return new Response(body === undefined ? null : typeof body === 'string' ? body : JSON.stringify(body), { status, headers });
}

describe('api client', () => {
	it('asks for browsing answers at a fresh address after a hide, and leaves other reads alone', async () => {
		const f = vi.fn(async () => reply(200, {}));
		const c = createClient(f, () => undefined);
		await c.get('/explore/head?type=all');
		c.freshBrowsing();
		await c.get('/explore/head?type=all');
		await c.get('/metadata/movie/1');
		await c.get('/users');
		const urls = f.mock.calls.map((x) => String((x as unknown[])[0]));
		expect(urls[0]).not.toContain('fresh=');
		expect(urls[1]).toMatch(/\/explore\/head\?type=all&fresh=\d+$/);
		expect(urls[2]).toMatch(/\/metadata\/movie\/1\?fresh=\d+$/);
		expect(urls[3]).not.toContain('fresh=');
	});

	it('shares one request between identical reads and forgets it after a change', async () => {
		const f = vi.fn(async () => reply(200, { n: [1] }));
		const c = createClient(f);
		const [a, b] = await Promise.all([c.get<{ n: number[] }>('/x'), c.get<{ n: number[] }>('/x')]);
		expect(f).toHaveBeenCalledTimes(1);
		a.n.push(2);
		expect(b.n).toEqual([1]);
		await c.get('/x');
		expect(f).toHaveBeenCalledTimes(1);
		await c.post('/y', {});
		await c.get('/x');
		expect(f).toHaveBeenCalledTimes(3);
	});

	it('turns a lookup that is off on this install into a calm error, not data', async () => {
		const f = vi.fn(async () => reply(200, { source_off: true, note: 'Some rows are off on this install.' }));
		const c = createClient(f);
		const e = await c.get('/discover/x').catch((x) => x);
		expect(isSourceOff(e)).toBe(true);
		expect(isSourceOff(new ApiError('no', 500))).toBe(false);
	});

	it('shows the friendly line of a hands-off refusal, not the short error', async () => {
		const c = createClient(vi.fn(async () => reply(409, { error: 'hands-off mode is on', text: 'Hands-off mode is on, so HolyArrs leaves the downloaded files alone.' })));
		const e = await c.post('/titles/1/rescan').catch((x) => x);
		expect(message(e)).toMatch(/^Hands-off mode is on, so HolyArrs leaves the downloaded files alone/);
		const sub = createClient(vi.fn(async () => reply(409, { error: 'hands-off mode is on', part: 'subtitles', text: 'x' })));
		expect(message(await sub.post('/parts/subtitles/on').catch((x) => x))).toMatch(/never opens the downloaded files/);
		const other = createClient(vi.fn(async () => reply(409, { error: 'busy', text: 'something else' })));
		expect(message(await other.post('/y').catch((x) => x))).toBe('busy');
	});

	it('does not keep a failed read', async () => {
		const f = vi.fn(async () => reply(500, { error: 'no' }));
		const c = createClient(f);
		await expect(c.get('/x')).rejects.toBeInstanceOf(ApiError);
		await expect(c.get('/x')).rejects.toBeInstanceOf(ApiError);
		expect(f).toHaveBeenCalledTimes(2);
	});

	it('prefixes /api/v1 and parses JSON', async () => {
		const f = vi.fn(async () => reply(200, { titles: [] }));
		const c = createClient(f);
		expect(await c.get('/titles')).toEqual({ titles: [] });
		expect(f).toHaveBeenCalledWith('/api/v1/titles', expect.objectContaining({ method: 'GET', credentials: 'same-origin' }));
	});

	it('sends the language the app is shown in, so titles and synopses come in it', async () => {
		const f = vi.fn(async (_u: string, _o?: RequestInit) => reply(200, {}));
		const c = createClient(f);
		await c.get('/metadata/movie/1');
		await c.post('/asks', {});
		for (const call of f.mock.calls) expect((call[1]?.headers as Record<string, string>)['X-HolyArrs-Language']).toBe(appLanguage());
	});

	it('sends the CSRF token on changes but not on reads', async () => {
		const f = vi.fn(async (_u: string, _o?: RequestInit) => reply(200, {}));
		const c = createClient(f);
		c.setCsrf('tok');
		await c.get('/titles');
		await c.post('/titles', { id: 'tmdb:1' });
		const getHeaders = f.mock.calls[0][1]?.headers as Record<string, string>;
		const postInit = f.mock.calls[1][1] as RequestInit;
		const postHeaders = postInit.headers as Record<string, string>;
		expect(getHeaders['X-CSRF-Token']).toBeUndefined();
		expect(postHeaders['X-CSRF-Token']).toBe('tok');
		expect(postHeaders['Content-Type']).toBe('application/json');
		expect(postInit.body).toBe('{"id":"tmdb:1"}');
	});

	it('returns undefined on 204', async () => {
		const c = createClient(async () => reply(204));
		expect(await c.del('/auth/keys/1')).toBeUndefined();
	});

	it('turns error bodies into ApiError with the server message and Retry-After', async () => {
		const c = createClient(async () => reply(429, { error: 'too many failed sign-ins' }, { 'Retry-After': '31' }));
		const err = (await c.post('/auth/login', {}).catch((e: unknown) => e)) as ApiError;
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(429);
		expect(err.message).toBe('too many failed sign-ins');
		expect(err.retryAfter).toBe(31);
		expect(message(err)).toBe('too many failed sign-ins');
	});

	it('handles plain-text errors and unreachable servers', async () => {
		const plain = createClient(async () => reply(500, 'boom\n'));
		await expect(plain.get('/x')).rejects.toMatchObject({ status: 500, message: 'boom' });
		const down = createClient(async () => {
			throw new TypeError('fetch failed');
		});
		await expect(down.get('/x')).rejects.toMatchObject({ status: 0 });
	});
	it("says a proxy's own 504 page is HolyArrs taking too long, not the proxy's HTML (#486)", async () => {
		const proxy = createClient(async () => reply(504, '<html><body>504 Gateway Time-out</body></html>'));
		await expect(proxy.get('/x')).rejects.toMatchObject({ status: 504, message: 'HolyArrs took too long to answer. Try again in a minute.' });
	});
	it("says Cloudflare's 524 page and an empty 502 are HolyArrs taking too long (#486)", async () => {
		const cf = createClient(async () => reply(524, '<!DOCTYPE html><title>A timeout occurred</title>'));
		await expect(cf.get('/x')).rejects.toMatchObject({ status: 524, message: 'HolyArrs took too long to answer. Try again in a minute.' });
		const empty = createClient(async () => reply(502, ''));
		await expect(empty.post('/x', {})).rejects.toMatchObject({ status: 502, message: 'HolyArrs took too long to answer. Try again in a minute.' });
	});

	it('reports a lost sign-in on 401, except from the sign-in calls', async () => {
		const c = createClient(async () => reply(401, { error: 'sign in first' }));
		const lost = vi.fn();
		c.onSignedOut(lost);
		await c.get('/titles').catch(() => {});
		expect(lost).toHaveBeenCalledTimes(1);
		await c.post('/auth/login', {}).catch(() => {});
		await c.post('/auth/oidc/finish', {}).catch(() => {});
		await c.post('/auth/forward/login', {}).catch(() => {});
		await c.post('/auth/reauth', {}).catch(() => {});
		await c.get('/auth/me').catch(() => {});
		expect(lost).toHaveBeenCalledTimes(1);
	});

	it('sends raw bodies as octet-stream', async () => {
		const f = vi.fn(async (_u: string, _o?: RequestInit) => reply(202, { staged: true }));
		const c = createClient(f);
		await c.request('/backups/restore', { method: 'POST', raw: 'zipbytes' });
		const h = f.mock.calls[0][1]?.headers as Record<string, string>;
		expect(h['Content-Type']).toBe('application/octet-stream');
		expect(f.mock.calls[0][1]?.body).toBe('zipbytes');
	});

	describe('kept answers', () => {
		it('keeps a read as long as its max-age, at most 60 s', async () => {
			vi.useFakeTimers();
			try {
				const f = vi.fn(async () => reply(200, { a: 1 }, { 'Cache-Control': 'private, max-age=60' }));
				const c = createClient(f);
				await c.get('/music/artists/x?part=core');
				vi.advanceTimersByTime(59_000);
				expect(c.has('/music/artists/x?part=core')).toBe(true);
				await c.get('/music/artists/x?part=core');
				expect(f).toHaveBeenCalledTimes(1);
				vi.advanceTimersByTime(2_000);
				expect(c.has('/music/artists/x?part=core')).toBe(false);
				await c.get('/music/artists/x?part=core');
				expect(f).toHaveBeenCalledTimes(2);
			} finally {
				vi.useRealTimers();
			}
		});

		it('keeps an answer fetched ahead (warm) longer, but never a no-store or incomplete one', async () => {
			vi.useFakeTimers();
			try {
				const f = vi.fn(async (u: string) => (u.endsWith('/no') ? reply(200, { a: 1 }, { 'Cache-Control': 'no-store' }) : u.endsWith('/part') ? reply(200, { incomplete: true }) : reply(200, { a: 1 })));
				const c = createClient(f);
				await c.warm('/metadata/movie/1', 30_000);
				await c.warm('/no', 30_000);
				await c.warm('/part', 30_000);
				await Promise.resolve();
				vi.advanceTimersByTime(20_000);
				expect(c.has('/metadata/movie/1')).toBe(true);
				expect(c.has('/no')).toBe(false);
				expect(c.has('/part')).toBe(false);
				await c.get('/metadata/movie/1');
				expect(f).toHaveBeenCalledTimes(3);
				vi.advanceTimersByTime(11_000);
				expect(c.has('/metadata/movie/1')).toBe(false);
			} finally {
				vi.useRealTimers();
			}
		});

		it('reads the keep from Cache-Control', () => {
			expect(keepFor('private, max-age=60')).toBe(60_000);
			expect(keepFor('private, max-age=3600')).toBe(60_000);
			expect(keepFor(null)).toBe(1_500);
			expect(keepFor('no-store')).toBe(0);
			expect(keepFor('no-cache, max-age=60')).toBe(0);
		});

		it('never keeps an incomplete answer or a no-store one', async () => {
			const f = vi.fn(async () => reply(200, { incomplete: true }, { 'Cache-Control': 'private, max-age=60' }));
			const c = createClient(f);
			await c.get('/music/albums/x?artist=y');
			expect(c.has('/music/albums/x?artist=y')).toBe(false);
			await c.get('/music/albums/x?artist=y');
			expect(f).toHaveBeenCalledTimes(2);
			const g = vi.fn(async () => reply(200, { a: 1 }, { 'Cache-Control': 'no-store' }));
			const d = createClient(g);
			await d.get('/x');
			await d.get('/x');
			expect(g).toHaveBeenCalledTimes(2);
			expect(isIncomplete({ incomplete: false })).toBe(false);
			const h = vi.fn(async () => reply(200, { building: true }, { 'Cache-Control': 'private, max-age=60' }));
			const e = createClient(h);
			await e.get('/new');
			expect(e.has('/new')).toBe(false);
		});

		it('forgets kept answers on a new session token and on a lost sign-in', async () => {
			let status = 200;
			const f = vi.fn(async () => reply(status, status === 200 ? { who: 'ana' } : { error: 'sign in' }, { 'Cache-Control': 'private, max-age=60' }));
			const c = createClient(f);
			c.setCsrf('t1');
			await c.get('/x');
			c.setCsrf('t1');
			expect(c.has('/x')).toBe(true);
			c.setCsrf('t2');
			expect(c.has('/x')).toBe(false);
			await c.get('/x');
			status = 401;
			await expect(c.get('/y')).rejects.toBeInstanceOf(ApiError);
			expect(c.has('/x')).toBe(false);
		});
	});
});

describe('a read that never answers (#447)', () => {
	it('ends as not answering and the next read asks again', async () => {
		vi.useFakeTimers();
		try {
			let n = 0;
			const f = vi.fn((_u: string, o?: RequestInit) => (n++ === 0 ? new Promise<Response>((_, no) => o?.signal?.addEventListener('abort', () => no(new DOMException('Aborted', 'AbortError')))) : Promise.resolve(reply(200, { ok: true }))));
			const c = createClient(f, () => undefined);
			const first = c.get('/settings/title-defaults');
			const seen = expect(first).rejects.toBeInstanceOf(ApiError);
			await vi.advanceTimersByTimeAsync(READ_WAIT + 1);
			await seen;
			await expect(c.get('/settings/title-defaults')).resolves.toEqual({ ok: true });
			expect(f).toHaveBeenCalledTimes(2);
		} finally {
			vi.useRealTimers();
		}
	});

	it('ends a read whose body stalls after the headers', async () => {
		vi.useFakeTimers();
		try {
			const f = vi.fn((_u: string, o?: RequestInit) => {
				const r = reply(200, { ok: true });
				Object.defineProperty(r, 'text', { value: () => new Promise<string>((_, no) => o?.signal?.addEventListener('abort', () => no(new DOMException('Aborted', 'AbortError')))) });
				return Promise.resolve(r);
			});
			const c = createClient(f, () => undefined);
			const seen = expect(c.get('/settings/title-defaults')).rejects.toBeInstanceOf(ApiError);
			await vi.advanceTimersByTimeAsync(READ_WAIT + 1);
			await seen;
		} finally {
			vi.useRealTimers();
		}
	});

	it('still ends a read the caller stopped as stopped, not as not answering', async () => {
		const f = vi.fn((_u: string, o?: RequestInit) => new Promise<Response>((_, no) => o?.signal?.addEventListener('abort', () => no(new DOMException('Aborted', 'AbortError')))));
		const c = createClient(f, () => undefined);
		const stop = new AbortController();
		const p = c.get('/slow', stop.signal);
		stop.abort();
		await expect(p).rejects.toMatchObject({ name: 'AbortError' });
	});

	it('ends a reply whose body stalls after the headers, and the next read asks again', async () => {
		vi.useFakeTimers();
		try {
			let n = 0;
			const stalled = () => ({ status: 200, ok: true, headers: new Headers(), text: () => new Promise<string>(() => {}) }) as unknown as Response;
			const f = vi.fn(() => Promise.resolve(n++ === 0 ? stalled() : reply(200, { ok: true })));
			const c = createClient(f, () => undefined);
			const seen = expect(c.get('/settings/title-defaults')).rejects.toBeInstanceOf(ApiError);
			await vi.advanceTimersByTimeAsync(READ_WAIT + 1);
			await seen;
			await expect(c.get('/settings/title-defaults')).resolves.toEqual({ ok: true });
		} finally {
			vi.useRealTimers();
		}
	});

	it('a read stopped while its body is still coming ends as stopped, not with late data', async () => {
		let give: (s: string) => void = () => {};
		const r = { status: 200, ok: true, headers: new Headers(), text: () => new Promise<string>((ok) => (give = ok)) } as unknown as Response;
		const c = createClient(vi.fn(() => Promise.resolve(r)), () => undefined);
		const stop = new AbortController();
		const p = c.request('/search?q=a', { signal: stop.signal });
		await new Promise((ok) => setTimeout(ok, 0));
		stop.abort();
		give('{"late":true}');
		await expect(p).rejects.toMatchObject({ name: 'AbortError' });
	});

	it('keeps reading a slow stream as long as chunks keep arriving', async () => {
		vi.useFakeTimers();
		try {
			const enc = new TextEncoder();
			const body = new ReadableStream<Uint8Array>({
				start(ctrl) {
					setTimeout(() => ctrl.enqueue(enc.encode('{"ok":')), READ_WAIT / 2);
					setTimeout(() => ctrl.enqueue(enc.encode('true,')), READ_WAIT);
					setTimeout(() => {
						ctrl.enqueue(enc.encode('"n":1}'));
						ctrl.close();
					}, READ_WAIT * 1.5);
				}
			});
			const c = createClient(async () => new Response(body, { status: 200 }), () => undefined);
			const p = c.get<{ ok: boolean; n: number }>('/titles?grid=1');
			await vi.advanceTimersByTimeAsync(READ_WAIT * 1.6);
			await expect(p).resolves.toEqual({ ok: true, n: 1 });
		} finally {
			vi.useRealTimers();
		}
	});

	it('ends a stream that stalls after an initial chunk', async () => {
		vi.useFakeTimers();
		try {
			const enc = new TextEncoder();
			const body = new ReadableStream<Uint8Array>({
				start(ctrl) {
					ctrl.enqueue(enc.encode('{"ok":'));
				}
			});
			const c = createClient(async () => new Response(body, { status: 200 }), () => undefined);
			const seen = expect(c.get('/titles?grid=1')).rejects.toBeInstanceOf(ApiError);
			await vi.advanceTimersByTimeAsync(READ_WAIT + 1);
			await seen;
		} finally {
			vi.useRealTimers();
		}
	});

	it('aborts a streaming read when the caller signal aborts', async () => {
		const enc = new TextEncoder();
		const body = new ReadableStream<Uint8Array>({
			start(ctrl) {
				ctrl.enqueue(enc.encode('{"ok":'));
			}
		});
		const c = createClient(async () => new Response(body, { status: 200 }), () => undefined);
		const stop = new AbortController();
		const p = c.get('/titles?grid=1', stop.signal);
		await new Promise((ok) => setTimeout(ok, 0));
		stop.abort();
		await expect(p).rejects.toMatchObject({ name: 'AbortError' });
	});
});
