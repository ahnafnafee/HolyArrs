import { describe, expect, it } from 'vitest';
import { bridgeCall, cardLink, mainPage, openCall, pageLoadFailed, playerCall, themedPage } from './plugin-cards.ts';

describe('plugin cards', () => {
	it.each([
		['/library/movies', { href: '/library/movies', external: false }],
		['/title/movie/12', { href: '/title/movie/12', external: false }],
		// The server already checked the host against the owner's approved websites; the client keeps the shape.
		['https://media.example.com/now', { href: 'https://media.example.com/now', external: true, host: 'media.example.com' }],
		['http://fs.home.arpa:8191/', { href: 'http://fs.home.arpa:8191/', external: true, host: 'fs.home.arpa' }],
		['//evil.example', undefined],
		['javascript:alert(1)', undefined],
		['ftp://media.example.com/', undefined],
		['https://user:pass@media.example.com/', undefined],
		['http://', undefined],
		['/../settings', undefined],
		['/api/v1/plugin-pages/x/call', undefined],
		['/api', undefined],
		['/x" onclick="y', undefined],
		[undefined, undefined]
	])('link %s', (link, want) => {
		expect(cardLink(link)).toEqual(want);
	});
});

describe('plugin page bridge', () => {
	const frame = {};
	const msg = (data: unknown, source: unknown = frame, origin = 'null') => ({ data, source, origin });
	it.each([
		['a good call', msg({ id: 1, method: 'GET', path: '/api/v1/titles' }), true],
		['from another window', msg({ id: 1, method: 'GET', path: '/api/v1/titles' }, {}), false],
		['from a real origin', msg({ id: 1, method: 'GET', path: '/api/v1/titles' }, frame, 'https://evil.example'), false],
		['outside the API', msg({ id: 1, method: 'GET', path: '/settings' }), false],
		['climbing', msg({ id: 1, method: 'GET', path: '/api/v1/../auth/me' }), false],
		['odd method', msg({ id: 1, method: 'PATCH', path: '/api/v1/titles' }), false],
		['no id', msg({ method: 'GET', path: '/api/v1/titles' }), false],
		['a stream link', msg({ id: 1, method: 'POST', path: '/api/v1/plugin-hooks/stream', body: { file_id: 1 } }), false],
		['a stream address', msg({ id: 1, method: 'GET', path: '/api/v1/plugin-stream/hms_x' }), false],
		['the player route', msg({ id: 1, method: 'POST', path: '/api/v1/plugin-pages/p/play', body: { file_id: 1 } }), false],
		['not an object', msg('GET /api/v1/titles'), false]
	])('%s', (_, e, ok) => {
		expect(bridgeCall(e, frame) !== null).toBe(ok);
	});
});

describe('plugin page player messages', () => {
	const frame = {};
	const msg = (data: unknown, source: unknown = frame, origin = 'null') => ({ data, source, origin });
	it.each([
		['play a file', msg({ id: 1, player: 'play', file_id: 7 }), { id: 1, op: 'play', file_id: 7 }],
		['seek', msg({ id: 2, player: 'seek', time: 12.5 }), { id: 2, op: 'seek', time: 12.5 }],
		['pause', msg({ id: 3, player: 'pause' }), { id: 3, op: 'pause' }],
		['close', msg({ id: 4, player: 'close' }), { id: 4, op: 'close' }],
		['play with no file', msg({ id: 1, player: 'play' }), null],
		['play with a path', msg({ id: 1, player: 'play', file_id: '/etc/passwd' }), null],
		['seek backwards past zero', msg({ id: 1, player: 'seek', time: -1 }), null],
		['an unknown op', msg({ id: 1, player: 'download', file_id: 1 }), null],
		['from another window', msg({ id: 1, player: 'pause' }, {}), null],
		['from a real origin', msg({ id: 1, player: 'pause' }, frame, 'https://evil.example'), null],
		['no id', msg({ player: 'pause' }), null]
	])('%s', (_, e, want) => {
		expect(playerCall(e, frame)).toEqual(want);
	});
});

describe('plugin page open messages', () => {
	const frame = {};
	const msg = (data: unknown, source: unknown = frame, origin = 'null') => ({ data, source, origin });
	it.each(['/library', '/library/412', '/library/412/albums/61208', '/downloads', '/title/movie/603', '/music/artist/ab-12', '/plugins/music-checks/review', '/add-ons/music-checks/review', '/requests'])('opens %s', (path) => {
		expect(openCall(msg({ id: 1, open: path }), frame)).toEqual({ id: 1, path });
	});
	it.each([
		'/', '/settings', '/settings/users', '/account', '/ai/approve', '/login', '/invite/abc', '/plugins', '/add-ons', '/api/v1/titles',
		'//evil.example', 'https://evil.example', 'javascript:alert(1)', '/library//x', '/library/../settings',
		'/library/%2e%2e/settings', '/library\..\settings', '/libraryx', '/library?x=1', '/library#x', '/library/412\n'
	])('refuses %s', (path) => {
		expect(openCall(msg({ id: 1, open: path }), frame)).toEqual({ id: 1, path: undefined });
	});
	it('ignores other windows, origins and shapes', () => {
		expect(openCall(msg({ id: 1, open: '/library' }, {}), frame)).toBeNull();
		expect(openCall(msg({ id: 1, open: '/library' }, frame, 'https://evil.example'), frame)).toBeNull();
		expect(openCall(msg({ open: '/library' }), frame)).toBeNull();
		expect(openCall(msg({ id: 1, method: 'GET', path: '/api/v1/titles' }), frame)).toBeNull();
	});
});

describe('themedPage', () => {
	it('adds the theme picked in HolyArrs to the page address', () => {
		expect(themedPage('/api/v1/plugin-page-files/tok/index.html', 'dark')).toBe('/api/v1/plugin-page-files/tok/index.html?theme=dark');
		expect(themedPage('/api/v1/plugin-page-files/tok/index.html?v=2', 'light')).toBe('/api/v1/plugin-page-files/tok/index.html?v=2&theme=light');
		expect(themedPage('/p/index.html#top', 'dark')).toBe('/p/index.html?theme=dark#top');
		expect(themedPage('/p/index.html?v=2#a#b', 'light')).toBe('/p/index.html?v=2&theme=light#a#b');
	});
});

describe('pageLoadFailed', () => {
	it('tells a refused or failed frame from a loaded one', () => {
		expect(pageLoadFailed([{ initiatorType: 'iframe', responseStatus: 200 }])).toBe(false);
		// Chrome: a frame refused by its own headers, or a dropped connection.
		expect(pageLoadFailed([{ initiatorType: 'iframe', responseStatus: 0 }])).toBe(true);
		// Firefox reports the error status itself.
		expect(pageLoadFailed([{ initiatorType: 'iframe', responseStatus: 404 }])).toBe(true);
		expect(pageLoadFailed([{ initiatorType: 'iframe', responseStatus: 502 }])).toBe(true);
	});
	it('counts the page as loaded when the browser says nothing', () => {
		expect(pageLoadFailed([])).toBe(false);
		// Safari has no status.
		expect(pageLoadFailed([{ initiatorType: 'iframe' }])).toBe(false);
		// Only the frame's own entry counts.
		expect(pageLoadFailed([{ initiatorType: 'fetch', responseStatus: 0 }])).toBe(false);
	});
});

describe('mainPage', () => {
	const pg = (plugin: string, id: string, on?: ('movie' | 'show')[]) => ({ plugin, id, title: id, on_titles: on });
	it('takes the plugin\'s first page in its own order', () => {
		expect(mainPage([pg('a', 'x'), pg('w', 'status'), pg('w', 'check')], 'w')?.id).toBe('status');
	});
	it('passes over a page that needs a title', () => {
		expect(mainPage([pg('w', 'check', ['movie']), pg('w', 'status')], 'w')?.id).toBe('status');
	});
	it('falls back to a title page when that is all there is', () => {
		expect(mainPage([pg('w', 'check', ['movie'])], 'w')?.id).toBe('check');
		expect(mainPage([pg('w', 'check', [])], 'w')?.id).toBe('check');
	});
	it('is empty for a plugin without pages', () => {
		expect(mainPage([pg('a', 'x')], 'w')).toBeUndefined();
	});
});
