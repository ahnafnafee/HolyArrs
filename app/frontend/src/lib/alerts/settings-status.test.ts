import { describe, expect, it } from 'vitest';
import { isBroken, fromServer, groupState, needsAttention, pageState, stateWords, type ServerStatus } from './settings-status.ts';
import { groupAt, groups, grouped, sectionFor, sections, visible } from '../core/settings.ts';
import { searchSettings, settingIndex } from '../../routes/settings/(home)/settings-search.ts';

const answer = (over: Partial<ServerStatus> = {}): ServerStatus => ({ items: [], unset: {}, known: [], metadata_up: true, ...over });

describe('fromServer', () => {
	it('turns the server answer into pages, groups and severities', () => {
		const a = fromServer(
			answer({
				items: [{ group: 'copies', page: '/settings/downloaders', text: 'qBit is not answering', severity: 'error' }],
				unset: { library: ['/settings/library-folders'] },
				known: ['/settings/sources'],
				metadata_up: false
			})
		);
		expect(a.items).toEqual([{ group: 'copies', href: '/settings/downloaders', text: 'qBit is not answering', severity: 'error' }]);
		expect(a.unset).toEqual({ library: ['/settings/library-folders'] });
		expect(a.known.has('/settings/sources')).toBe(true);
		expect(a.metadataUp).toBe(false);
	});

	it('copes with missing lists', () => {
		const a = fromServer({} as ServerStatus);
		expect(a.items).toEqual([]);
		expect(a.unset).toEqual({});
		expect(a.known.size).toBe(0);
	});

	it('an empty answer is not known anywhere', () => {
		expect(fromServer(null).known.size).toBe(0);
	});
});

describe('groupState and pageState', () => {
	it('says All set when every known page is fine', () => {
		const a = fromServer(answer({ known: ['/settings/sources', '/settings/downloaders'] }));
		expect(stateWords(groupState(a, ['/settings/sources', '/settings/downloaders']))).toBe('All set');
	});

	it('counts what needs attention per group and per page', () => {
		const a = fromServer(
			answer({
				items: [
					{ group: 'copies', page: '/settings/downloaders', text: 'qBit is not answering', severity: 'error' },
					{ group: 'copies', page: '/settings/downloaders', text: 'Downloader check failed', severity: 'error' }
				],
				known: ['/settings/sources']
			})
		);
		expect(groupState(a, ['/settings/sources', '/settings/downloaders'])).toEqual({ state: 'attention', count: 2 });
		expect(pageState(a, '/settings/sources').state).toBe('ok');
		expect(stateWords(pageState(a, '/settings/downloaders'))).toBe('2 need attention');
		expect(isBroken(a, ['/settings/downloaders'])).toBe(true);
		expect(isBroken(a, ['/settings/sources'])).toBe(false);
	});

	it('one item reads in the singular', () => {
		const a = fromServer(answer({ items: [{ group: 'maintenance', page: '/settings/backups', text: 'No backup yet', severity: 'warning' }] }));
		expect(stateWords(groupState(a, ['/settings/backups']))).toBe('1 needs attention');
	});

	it('says Not set up for pages the server lists as unset', () => {
		const a = fromServer(answer({ unset: { library: ['/settings/library-folders'], copies: ['/settings/sources', '/settings/downloaders'] } }));
		expect(stateWords(groupState(a, ['/settings/library-folders']))).toBe('Not set up');
		expect(pageState(a, '/settings/downloaders').state).toBe('unset');
	});

	it('says nothing about pages it knows nothing of', () => {
		const a = fromServer(answer());
		expect(stateWords(groupState(a, ['/settings/sign-in']))).toBe('');
		expect(stateWords({ state: 'attention', count: 2 })).toBe('2 need attention');
	});
});

describe('settings groups', () => {
	it('puts every page in a known section and keeps Profile open to everyone', () => {
		const ids = new Set(groups.map((g) => g.id));
		for (const s of sections) expect(ids.has(s.group)).toBe(true);
		const none = visible(sections, () => false).map((s) => s.href);
		expect(none).toEqual(['/settings/account', '/settings/security', '/settings/appearance', '/settings/home-explore', '/settings/my-alerts']);
	});

	it('makes seven home sections in the locked order, Profile apart', () => {
		const home = groups.filter((g) => g.id !== 'profile');
		expect(home.map((g) => g.label)).toEqual(['Libraries', 'Downloads', 'Media Quality', 'Users & Access', 'Connected Apps', 'Notifications', 'System']);
		expect(grouped(sections).find((g) => g.group.id === 'quality')!.items.map((i) => i.href)).toEqual(['/settings/pick-rules', '/settings/search']);
		expect(sections.some((s) => s.href === '/settings/logs')).toBe(false);
	});

	it('lists Folders for people who can change settings and keeps Storage for the owner', () => {
		const pages = grouped(visible(sections, (p) => p === 'settings')).flatMap((g) => g.items.map((s) => s.href));
		expect(pages).toContain('/settings/library-folders');
		expect(pages).not.toContain('/settings/storage');

		const owner = grouped(visible(sections, () => true));
		expect(owner.find((g) => g.group.id === 'libraries')?.items).toContainEqual(expect.objectContaining({ href: '/settings/library-folders' }));
		expect(owner.find((g) => g.group.id === 'system')?.items).toContainEqual(expect.objectContaining({ href: '/settings/storage' }));
	});

	it('finds the page a nested path belongs to, and a section by its own address', () => {
		expect(sectionFor(sections, '/settings/sources/3')?.label).toBe('Indexers');
		expect(groupAt('/settings/apps')?.label).toBe('Connected Apps');
		expect(groupAt('/settings/users')).toBeUndefined();
	});
});

describe('searchSettings', () => {
	const all = () => true;
	it('finds one setting by its label, and labels that start with the words come first', () => {
		const r = searchSettings('keep deleted', all);
		expect(r[0]).toMatchObject({ href: '/settings/naming', anchor: 'holding-days' });
	});

	it('finds a setting by another word for it', () => {
		expect(searchSettings('dark mode', all)[0].anchor).toBe('theme');
		expect(searchSettings('indexer', all)[0].href).toBe('/settings/sources');
		expect(searchSettings('2fa', all).map((r) => r.anchor)).toContain('twofactor-me');
		expect(searchSettings('telegram', all)[0].href).toBe('/settings/alerts');
		for (const app of ['ntfy', 'gotify', 'pushover']) expect(searchSettings(app, all)[0].href).toBe('/settings/alerts');
	});

	it('every word must match, and pages a person may not open are left out', () => {
		expect(searchSettings('season pack zebra', all)).toEqual([]);
		const r = searchSettings('password', (h) => h === '/settings/account');
		expect(r.every((x) => x.href === '/settings/account')).toBe(true);
		expect(r.length).toBeGreaterThan(0);
	});

	it('matches the group name too', () => {
		const g = searchSettings('downloads indexers', all, (h) => (sections.find((s) => s.href === h)?.group === 'downloads' ? 'Downloads' : ''));
		expect(g[0].href).toBe('/settings/sources');
	});

	it('every entry points at a page that exists', () => {
		// Logs moved to the Status page; their entry still opens them there.
		const hrefs = new Set([...sections.map((s) => s.href), '/settings/logs']);
		for (const e of settingIndex) expect(hrefs.has(e.href), e.href).toBe(true);
	});
});

describe('every setting a search finds is on its page', () => {
	it('each anchor is an id in that page (or My account)', async () => {
		const { existsSync, readFileSync, readdirSync } = await import('node:fs');
		const { join, dirname } = await import('node:path');
		const root = join(process.cwd(), 'src');
		const missing: string[] = [];
		for (const e of settingIndex) {
			if (!e.anchor) continue;
			const file = e.href === '/settings/account' ? join(root, 'lib', 'accounts', 'Account.svelte') : e.href === '/settings/logs' ? join(root, 'lib', 'health', 'LogsView.svelte') : join(root, 'routes', ...e.href.split('/').filter(Boolean), '+page.svelte');
			// A page's own parts (other .svelte files beside it) count too; My account is split across its parts in lib/accounts.
			const parts = readdirSync(dirname(file)).filter((f) => f.endsWith('.svelte') && f !== (e.href === '/settings/account' ? 'Account.svelte' : e.href === '/settings/logs' ? 'LogsView.svelte' : '+page.svelte'));
			// Parts the page takes from a module's index.ts count too.
			const own = readFileSync(file, 'utf8');
			// A page that shows another page's parts (Download Handling shows the Downloaders page's settings) counts that page too.
			const wrapped = [...own.matchAll(/from '(\.\.\/[a-z-]+\/\+page\.svelte)'/g)].map(([, rel]) => join(dirname(file), rel));
			const page = [own, ...wrapped.map((f) => readFileSync(f, 'utf8'))].join('\n');
			const fromModules = [...page.matchAll(/import \{([^}]*)\} from '#lib\/([a-z]+)\/index\.ts'/g)].flatMap(([, names, m]) =>
				names.split(',').map((n) => join(root, 'lib', m, n.trim() + '.svelte'))
			);
			const text = [file, ...wrapped, ...parts.map((f) => join(dirname(file), f)), ...fromModules.filter((f) => existsSync(f))].map((f) => readFileSync(f, 'utf8')).join('\n');
			const way = e.anchor.match(/^(plex|jellyfin|emby|silo)-card$/);
			const found = text.includes(`id="${e.anchor}"`) || text.includes(`id: '${e.anchor}'`) || (way && text.includes('id="{w}-card"'));
			if (!found) missing.push(`${e.href}#${e.anchor}`);
		}
		expect(missing).toEqual([]);
	});
});

describe('needsAttention', () => {
	it('flags the side menu only when something needs a fix', () => {
		expect(needsAttention(null)).toBe(false);
		expect(needsAttention(fromServer(null))).toBe(false);
		expect(needsAttention(fromServer({ items: [], unset: { copies: ['/settings/sources'] }, known: [], metadata_up: true }))).toBe(false);
		expect(needsAttention(fromServer({ items: [{ group: 'copies', page: '/settings/sources', text: 'The Source A is close to its search limit (8 of 10)', severity: 'warning' }], unset: {}, known: [], metadata_up: true }))).toBe(true);
	});
});

describe('needsAttention (#786)', () => {
	const item = (severity: 'info' | 'warning' | 'error') => ({ group: 'copies', page: '/settings/downloaders', text: 'x', severity });
	it('an info item alone does not light the dot', () => {
		expect(needsAttention(fromServer(answer({ items: [item('info')] })))).toBe(false);
	});
	it('a warning or an error lights it', () => {
		expect(needsAttention(fromServer(answer({ items: [item('info'), item('warning')] })))).toBe(true);
		expect(needsAttention(fromServer(answer({ items: [item('error')] })))).toBe(true);
	});
});

describe('info items do not need attention (#1192)', () => {
	const note = { group: 'library', page: '/settings/tmdb', text: 'Details come from your own keys; some rows are off on this install', severity: 'info' as const };
	const a = () => fromServer(answer({ items: [note], known: ['/settings/tmdb'] }));
	it('a page with only a note is ok, not attention', () => {
		expect(pageState(a(), '/settings/tmdb')).toEqual({ state: 'ok', count: 0 });
		expect(groupState(a(), ['/settings/tmdb'])).toEqual({ state: 'ok', count: 0 });
	});
	it('a warning next to a note counts once', () => {
		const w = { ...note, text: 'w', severity: 'warning' as const };
		const b = fromServer(answer({ items: [note, w], known: ['/settings/tmdb'] }));
		expect(pageState(b, '/settings/tmdb')).toEqual({ state: 'attention', count: 1 });
	});
});
