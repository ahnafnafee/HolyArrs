import { buildNav, currentHref, destinations, filterDestinations, homeHref, isCurrent, readShutSections, readSidebarPref, sectionNews, shellMode, writeShutSections, writeSidebarPref, SIDEBAR_SHUT_KEY, type NavInput, type NavItem } from './nav.ts';
import { describe, expect, it } from 'vitest';

const owner: NavInput = { allowed: () => true, off: () => false, kinds: ['movie', 'show', 'artist'], waitingAsks: 3, decisions: 1, unread: 0 };
const memberPerms = new Set(['wishlist']);
const member: NavInput = { ...owner, allowed: (n) => memberPerms.has(n) };

const labels = (input: NavInput) => buildNav(input).map((s) => [s.label, s.items.map((i) => i.label)]);

describe('buildNav', () => {
	it('flags Settings only for people who change settings', () => {
		const settings = (i: NavInput) => buildNav(i).flatMap((s) => s.items).find((x) => x.href === '/settings');
		expect(settings({ ...owner, settingsAttention: true })?.dot).toBe(true);
		expect(settings(owner)?.dot).toBeUndefined();
		const usersOnly = new Set(['staff', 'users', 'manage']);
		expect(settings({ ...owner, settingsAttention: true, allowed: (n) => usersOnly.has(n) })?.dot).toBeUndefined();
		expect(settings({ ...member, settingsAttention: true })).toBeUndefined();
	});
	it('gives owners every section, with Requests last under Your stuff', () => {
		expect(labels(owner)).toEqual([
			[null, ['Home', 'Explore', 'New & Popular']],
			['Library', ['Movies', 'TV shows', 'Music', 'Stats']],
			['Your stuff', ['Calendar', 'Requests']],
			['Activity', ['Downloads', 'History']],
			['System', ['Status', 'Add-ons', 'Settings']]
		]);
	});
	it('lists Library stats only for people who manage the Library', () => {
		const lib = (i: NavInput) => buildNav(i).find((s) => s.id === 'library')?.items.map((x) => x.href);
		expect(lib(owner)).toContain('/library/stats');
		expect(lib(member)).not.toContain('/library/stats');
		expect(lib({ ...owner, off: (h) => h === '/library/stats' })).not.toContain('/library/stats');
	});
	it('hides Music from a Kid, because music has no age ratings', () => {
		expect(labels({ ...member, kid: true })[1]).toEqual(['Library', ['Movies', 'TV shows']]);
	});
	it('hides Manage from members but keeps Home, and lets them watch their Downloads', () => {
		expect(labels(member)).toEqual([
			[null, ['Home', 'Explore', 'New & Popular']],
			['Library', ['Movies', 'TV shows', 'Music']],
			['Your stuff', ['Downloads', 'Calendar', 'Requests']]
		]);
	});
	it('shows each Manage item by its own permission', () => {
		const approverOnly = new Set(['approve', 'manage', 'wishlist']);
		const nav = buildNav({ ...owner, allowed: (n) => approverOnly.has(n) });
		expect(nav.find((s) => s.id === 'activity')).toBeUndefined();
		expect(nav.find((s) => s.id === 'system')).toBeUndefined();
		expect(nav.find((s) => s.id === 'yours')?.items.map((i) => i.label)).toEqual(['Downloads', 'Calendar', 'Requests']);
	});
	it('shows Settings to someone who only manages users', () => {
		const usersOnly = new Set(['staff']);
		const nav = buildNav({ ...owner, allowed: (n) => usersOnly.has(n) });
		expect(nav.find((s) => s.id === 'system')?.items.map((i) => i.label)).toEqual(['Settings']);
	});
	it('drops places whose part is off', () => {
		const nav = buildNav({ ...owner, kinds: ['show'], off: (h) => h === '/requests' });
		expect(nav.find((s) => s.id === 'library')?.items.map((i) => i.label)).toEqual(['TV shows', 'Stats']);
		expect(nav.find((s) => s.id === 'yours')?.items.map((i) => i.label)).not.toContain('Requests');
	});
	it('shows Playback to the owner and admins, never to members', () => {
		const playback = (i: NavInput) => buildNav({ ...i, playbackEnabled: true }).flatMap((s) => s.items).some((x) => x.href === '/activity/playback');
		const adminOnly = new Set(['owner_or_admin']);
		expect(playback(owner)).toBe(true);
		expect(playback({ ...owner, allowed: (n) => adminOnly.has(n) })).toBe(true);
		expect(playback(member)).toBe(false);
		expect(buildNav({ ...owner, playbackEnabled: false }).flatMap((s) => s.items).some((x) => x.href === '/activity/playback')).toBe(false);
	});
	it('carries the badge counts', () => {
		const nav = buildNav(owner);
		const manage = nav.find((s) => s.id === 'activity')!;
		expect(nav.find((s) => s.id === 'yours')!.items.find((i) => i.label === 'Requests')?.badge).toBe(3);
		expect(manage.items.find((i) => i.label === 'Downloads')?.badge).toBe(1);
	});
});

describe('current page', () => {
	const q = (s = '') => new URLSearchParams(s);
	it('matches kinds by query and paths by prefix', () => {
		expect(isCurrent({ href: '/library?kind=movie' }, '/library', q('kind=movie'))).toBe(true);
		expect(isCurrent({ href: '/library?kind=movie' }, '/library', q('kind=show'))).toBe(false);
		expect(isCurrent({ href: '/' }, '/library', q())).toBe(false);
		expect(isCurrent({ href: '/downloads', also: ['/downloads/decide'] }, '/downloads/decide', q())).toBe(true);
		expect(isCurrent({ href: '/settings' }, '/settings/naming', q())).toBe(true);
	});
	it('selects one row: the most specific', () => {
		const items = [{ href: '/downloads' }, { href: '/downloads/history' }];
		expect(currentHref(items, '/downloads/history', q())).toBe('/downloads/history');
		expect(currentHref(items, '/calendar', q())).toBeNull();
	});
});

describe('palette', () => {
	const list = destinations(buildNav(owner), [{ href: '/account', label: 'Account', icon: 'user', section: 'You' }]);
	it('lists each place once', () => {
		expect(list.filter((d) => d.href === '/requests')).toHaveLength(1);
		expect(list.at(-1)?.label).toBe('Account');
	});
	it('ranks starts-with before contains', () => {
		expect(filterDestinations(list, 'mo').map((d) => d.label).slice(0, 2)).toEqual(['Movies']);
		expect(filterDestinations(list, 'shows').map((d) => d.label)).toEqual(['TV shows']);
		expect(filterDestinations(list, 'zzz')).toEqual([]);
		expect(filterDestinations(list, ' ')).toHaveLength(list.length);
	});
});

describe('shell helpers', () => {
	it('reads and writes the sidebar choice safely', () => {
		const store = new Map<string, string>();
		const s = { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) };
		expect(readSidebarPref(s)).toBe('expanded');
		writeSidebarPref(s, 'collapsed');
		expect(readSidebarPref(s)).toBe('collapsed');
		const refusing = {
			getItem: (): string | null => {
				throw Error('denied');
			},
			setItem: (): void => {
				throw Error('denied');
			}
		};
		expect(readSidebarPref(refusing)).toBe('expanded');
		expect(() => writeSidebarPref(refusing, 'collapsed')).not.toThrow();
		expect(readSidebarPref(undefined)).toBe('expanded');
	});
	it('keeps folded menu sections and treats anything unreadable as all open', () => {
		const store = new Map<string, string>();
		const s = { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) };
		expect(readShutSections(s)).toEqual([]);
		writeShutSections(s, ['library', 'settings-downloads']);
		expect(readShutSections(s)).toEqual(['library', 'settings-downloads']);
		store.set(SIDEBAR_SHUT_KEY, 'not json');
		expect(readShutSections(s)).toEqual([]);
		store.set(SIDEBAR_SHUT_KEY, '{"library":true}');
		expect(readShutSections(s)).toEqual([]);
		store.set(SIDEBAR_SHUT_KEY, '["library",3,null]');
		expect(readShutSections(s)).toEqual(['library']);
		const refusing = {
			getItem: (): string | null => {
				throw Error('denied');
			},
			setItem: (): void => {
				throw Error('denied');
			}
		};
		expect(readShutSections(refusing)).toEqual([]);
		expect(() => writeShutSections(refusing, ['library'])).not.toThrow();
		expect(readShutSections(undefined)).toEqual([]);
	});
	it('adds up what the rows of a folded section would show', () => {
		const row = (over: Partial<NavItem>): NavItem => ({ href: '/x', label: 'X', icon: 'clock', need: null, ...over });
		expect(sectionNews([row({}), row({ badge: 0, badgeLabel: '0 waiting' })])).toEqual({ count: 0, dot: false, words: '' });
		expect(sectionNews([row({ badge: 2, badgeLabel: '2 waiting' }), row({ badge: 1 })])).toEqual({ count: 3, dot: false, words: ', 2 waiting, 1' });
		expect(sectionNews([row({ dot: true }), row({})])).toEqual({ count: 0, dot: true, words: ', needs attention' });
		expect(sectionNews([row({ dot: true }), row({ dot: 'bad' })]).dot).toBe('bad');
	});
	it('maps widths to shell modes', () => {
		expect(shellMode(390)).toBe('phone');
		expect(shellMode(834)).toBe('tablet');
		expect(shellMode(1024)).toBe('tablet');
		expect(shellMode(1120)).toBe('desktop');
	});
	it('sends the logo Home for everyone', () => {
		expect(homeHref()).toBe('/');
	});
});

describe('pinned plugin pages (#2147)', () => {
	const page = (id: string, sidebar?: { section: string; heading?: string; section_weight?: number; weight?: number }, pinned = true) => ({ plugin: 'live', id, title: id, pinned, sidebar });
	const at = (i: NavInput, id: string) => buildNav(i).find((s) => s.id === id)?.items.map((x) => x.href.replace('/add-ons/live/', '+'));

	it('weighs a page against the built-in rows, built-in first at the same weight', () => {
		expect(at({ ...owner, pages: [page('a', { section: 'activity', weight: 0 })] }, 'activity')?.slice(0, 3)).toEqual(['/downloads', '+a', '/downloads/history']);
		expect(at({ ...owner, pages: [page('a', { section: 'activity', weight: 2 })] }, 'activity')?.slice(1, 4)).toEqual(['/downloads/history', '+a']);
		expect(at({ ...owner, pages: [page('a', { section: 'activity' })] }, 'activity')?.at(-1)).toBe('+a');
	});
	it('makes the plugin its own section, placed by weight', () => {
		const ids = (w?: number) => buildNav({ ...owner, pages: [page('a', { section: 'tv', heading: 'Live TV', section_weight: w })] }).map((s) => s.id);
		expect(ids()).toEqual(['top', 'library', 'yours', 'activity', 'system', 'plugin-tv']);
		expect(ids(1)).toEqual(['top', 'library', 'plugin-tv', 'yours', 'activity', 'system']);
	});
	it('shares a section between two plugins at the lowest weight given', () => {
		const pages = [{ ...page('a', { section: 'tv', heading: 'Live TV' }), plugin: 'a' }, { ...page('b', { section: 'tv', heading: 'TV', section_weight: 1 }), plugin: 'b' }];
		const nav = buildNav({ ...owner, pages });
		expect(nav.map((s) => s.id)).toEqual(['top', 'library', 'plugin-tv', 'yours', 'activity', 'system']);
		expect(nav[2].label).toBe('Live TV');
		expect(nav[2].items).toHaveLength(2);
	});
	it("puts a page where the owner chose, over the plugin's suggestion", () => {
		const put = (place: { section: string; after?: string }) => buildNav({ ...owner, pages: [{ ...page('a', { section: 'tv', heading: 'Live TV' }), place }] });
		const hrefs = (place: { section: string; after?: string }, id: string) => put(place).find((s) => s.id === id)?.items.map((i) => i.href.replace('/add-ons/live/', '+'));
		expect(hrefs({ section: 'activity' }, 'activity')?.slice(0, 2)).toEqual(['+a', '/downloads']);
		expect(hrefs({ section: 'activity', after: '/downloads' }, 'activity')?.slice(0, 3)).toEqual(['/downloads', '+a', '/downloads/history']);
		// The row is gone: last in the section. The section is unknown: the suggestion.
		expect(hrefs({ section: 'activity', after: '/gone' }, 'activity')?.at(-1)).toBe('+a');
		// A member has Downloads in another section, and the page follows it there.
		const theirs = buildNav({ ...owner, allowed: () => false, pages: [{ ...page('a'), place: { section: 'activity', after: '/downloads' } }] });
		expect(theirs.some((s) => s.id === 'activity')).toBe(false);
		expect(theirs.find((s) => s.id === 'yours')?.items.map((i) => i.href).slice(0, 2)).toEqual(['/downloads', '/add-ons/live/a']);
		expect(put({ section: 'gone' }).some((s) => s.id === 'plugin-tv')).toBe(true);
		expect(put({ section: 'activity' }).some((s) => s.id === 'plugin-tv')).toBe(false);
	});
	it('puts a page with no suggestion under one plugin heading', () => {
		expect(at({ ...owner, pages: [page('b'), page('a')] }, 'plugin-')).toEqual(['+a', '+b']);
	});
	it('lists nothing unpinned and leaves no empty heading', () => {
		expect(buildNav({ ...owner, pages: [page('a', { section: 'tv', heading: 'Live TV' }, false)] })).toEqual(buildNav(owner));
	});
	it('selects the pinned page instead of Plugins', () => {
		const list = buildNav({ ...owner, pages: [page('a')] }).flatMap((s) => s.items);
		expect(currentHref(list, '/add-ons/live/a', new URLSearchParams())).toBe('/add-ons/live/a');
	});
});

describe('plugin pages (#1453)', () => {
	const items = (i: NavInput) => buildNav(i).flatMap((s) => s.items);
	it('are not listed in the sidebar unless pinned; Add-ons stays current on them and on its Themes tab', () => {
		const list = items(owner);
		expect(list.filter((x) => x.href.startsWith('/add-ons'))).toHaveLength(1);
		expect(list.some((x) => x.href.startsWith('/plugins'))).toBe(false);
		expect(currentHref(list, '/add-ons/player/watch', new URLSearchParams())).toBe('/add-ons');
		expect(currentHref(list, '/add-ons/themes', new URLSearchParams())).toBe('/add-ons');
	});
});
