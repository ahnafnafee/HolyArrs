// The app's places, grouped the way the sidebar shows them. Pure, so the permission rules are testable without a browser.

import type { IconName } from '#lib/ui/Icon.svelte';
import type { PluginPageEntry } from '#lib/ui/plugin-cards.ts';
import { t } from '#lib/core/i18n/i18n.svelte.ts';

export type Need = 'manage_library' | 'settings' | 'wishlist' | 'approve' | 'staff' | 'manage' | 'owner' | 'owner_or_admin' | null;

export interface NavItem {
	href: string;
	label: string;
	icon: IconName;
	need: Need;
	/** Other paths that count as this place (for the selected row). */
	also?: string[];
	badge?: number;
	badgeLabel?: string;
	/** Overall progress, 0 to 100, drawn as a ring around the icon. */
	ring?: number;
	/** A small "needs attention" flag (Settings, for people who change settings). */
	dot?: boolean | 'bad';
}

export interface NavSection {
	// The app's own sections, or a Settings section while the menu shows Settings.
	id: 'top' | 'library' | 'yours' | 'activity' | 'system' | `plugin-${string}` | `settings-${string}`;
	label: string | null;
	/** A Settings section's icon: shown on its accordion row. */
	icon?: IconName;
	/** A Settings section's own page: its heading links there. */
	href?: string;
	items: NavItem[];
}

export interface NavInput {
	allowed: (need: Exclude<Need, null>) => boolean;
	/** True when the part that owns this path is turned off. */
	off: (href: string) => boolean;
	/** Library kinds whose part is on: movie, show, artist. */
	kinds: ('movie' | 'show' | 'artist')[];
	waitingAsks: number;
	decisions: number;
	/** Downloads moving now and their average percent (staff only). */
	active?: { count: number; percent: number };
	unread: number;
	/** A Kid (age-rating limit) never sees music: it carries no rating. */
	kid?: boolean;
	/** Something in Settings needs a fix (only known to people who change settings). */
	settingsAttention?: boolean | 'bad';
	playbackEnabled?: boolean;
	/** Pages of running plugins; the ones the owner pinned get a row. */
	pages?: PluginPageEntry[];
}

export interface Destination {
	href: string;
	label: string;
	icon: IconName;
	section: string;
}

export type SidebarPref = 'expanded' | 'collapsed';

export type ShellMode = 'phone' | 'tablet' | 'desktop';

const kindItem = (k: 'movie' | 'show' | 'artist'): NavItem => {
	if (k === 'movie') return { href: '/library?kind=movie', label: t('frame.nav.movies'), icon: 'film', need: null };
	if (k === 'show') return { href: '/library?kind=show', label: t('frame.nav.shows'), icon: 'tv', need: null };
	return { href: '/library?kind=artist', label: t('frame.nav.music'), icon: 'music', need: null };
};

/** The sections this person may see, empty ones left out. */
export function buildNav(input: NavInput): NavSection[] {
	const ok = (i: NavItem) => (i.need === null || input.allowed(i.need)) && !input.off(i.href.split('?')[0]);
	const approver = input.allowed('approve');
	const sections: NavSection[] = [
		{
			id: 'top',
			label: null,
			items: [
				{ href: '/', label: t('frame.nav.home'), icon: 'home', need: null },
				{ href: '/explore', label: t('frame.nav.explore'), icon: 'compass', need: null },
				{ href: '/popular', label: t('frame.nav.newPopular'), icon: 'sparkle', need: null }
			]
		},
		{
			id: 'library',
			label: t('frame.nav.library'),
			items: [
				// Movie series live in the Library's Filter menu and its Group by series choice.
				...input.kinds.filter((k) => !(input.kid && k === 'artist')).map((k) => kindItem(k)),
				// Library stats, for people who look after the Library (also linked from the Sort and filter panel).
				{ href: '/library/stats', label: t('frame.nav.stats'), icon: 'gauge', need: 'manage_library' }
			]
		},
		{
			id: 'yours',
			label: t('frame.nav.yours'),
			items: [
				// Everyone else watches the downloads for what they asked for.
				...(!input.allowed('manage_library') ? [{ href: '/downloads', label: t('frame.nav.downloads'), icon: 'download', need: null } as NavItem] : []),
				{ href: '/calendar', label: t('frame.nav.calendar'), icon: 'calendar', need: null },
				// Everyone finds Requests here; people who approve see how many are waiting.
				{ href: '/requests', label: t('frame.nav.requests'), icon: 'requests', need: 'wishlist', ...(approver ? { badge: input.waitingAsks, badgeLabel: t('frame.nav.waiting', { n: input.waitingAsks }) } : { badge: input.unread, badgeLabel: t('frame.nav.new', { n: input.unread }) }) }
			]
		},
		{
			id: 'activity',
			label: t('frame.nav.activity'),
			items: input.allowed('manage') || input.allowed('staff') || (input.playbackEnabled && input.allowed('owner_or_admin'))
				? [
						{ href: '/downloads', label: t('frame.nav.downloads'), icon: 'download', need: 'manage_library', also: ['/downloads/decide'], ...downloadsBadge(input) },
						{ href: '/downloads/history', label: t('frame.nav.history'), icon: 'clock', need: 'manage_library' },
						...(input.playbackEnabled ? [{ href: '/activity/playback', label: t('settings.mediaServers.playback.title'), icon: 'play', need: 'owner_or_admin' } as const] : [])
					]
				: []
		},
		{
			id: 'system',
			label: t('frame.nav.system'),
			items: input.allowed('manage') || input.allowed('staff')
				? [
						{ href: '/health', label: t('frame.nav.status'), icon: 'shield', need: 'manage_library' },
						{ href: '/add-ons', label: t('frame.nav.plugins'), icon: 'grid', need: 'owner' },
						{ href: '/settings', label: t('frame.nav.settings'), icon: 'settings', need: 'staff', ...(input.settingsAttention && input.allowed('settings') ? { dot: input.settingsAttention } : {}) }
					]
				: []
		}
	];
	return withPins(sections, ok, input.pages ?? []).filter((s) => s.items.length > 0);
}

/**
 * Puts the pinned plugin pages among the app's own rows. A built-in section or
 * row weighs its place in the list above (from 0) and goes first at the same
 * weight. A page with no suggestion goes under "Plugin pages" at the end. The
 * owner's own spot for a page counts over the suggestion.
 */
function withPins(own: NavSection[], ok: (i: NavItem) => boolean, pages: PluginPageEntry[]): NavSection[] {
	type Row = { item: NavItem; weight: number; rank: number };
	// Weights count the whole list, so a row this person can't see moves nothing.
	const out = own.map((s, i) => ({ section: s, weight: i, rank: 0, rows: s.items.map((item, w): Row => ({ item, weight: w, rank: 0 })).filter((r) => ok(r.item)) }));
	const pinned = pages.filter((p) => p.pinned).sort((a, b) => a.plugin.localeCompare(b.plugin) || a.id.localeCompare(b.id));
	for (const p of pinned) {
		// The row may sit in another section for this person: a member has Downloads under Your stuff.
		const has = (o: NavSection) => o.items.some((i) => i.href === p.place?.after);
		const asked = own.find((o) => o.id === p.place?.section);
		const home = asked && (has(asked) ? asked : (own.find(has) ?? asked));
		const placed = out.find((o) => o.section === home);
		const href = `/add-ons/${encodeURIComponent(p.plugin)}/${encodeURIComponent(p.id)}`;
		const item: NavItem = { href, label: p.title, icon: 'plug', need: null };
		if (placed) {
			// After a row that is gone (its part is off), the page goes last in the section.
			const at = placed.section.items.findIndex((i) => i.href === p.place?.after);
			placed.rows.push({ item, weight: !p.place?.after ? -1 : at < 0 ? 1001 : at, rank: 1 });
			continue;
		}
		const want = p.sidebar;
		let to = out.find((s) => s.section.id === (want?.heading && !own.some((o) => o.id === want.section) ? `plugin-${want.section}` : (want?.section ?? 'plugin-')));
		if (!to) {
			const id: NavSection['id'] = want?.heading ? `plugin-${want.section}` : 'plugin-';
			const label = want?.heading || t('frame.layout.pluginPages');
			// Without a weight a new heading goes after the app's own.
			to = { section: { id, label, items: [] }, weight: 1001, rank: 1, rows: [] };
			out.push(to);
		}
		// Plugins may share a section of their own: the lowest weight any of them gives counts.
		if (to.rank) to.weight = Math.min(to.weight, want?.section_weight ?? 1001);
		to.rows.push({ item, weight: want?.weight ?? 1001, rank: 1 });
	}
	const order = (a: { weight: number; rank: number }, b: { weight: number; rank: number }) => a.weight - b.weight || a.rank - b.rank;
	return out.sort(order).map((s) => ({ ...s.section, items: s.rows.sort(order).map((r) => r.item) }));
}

/** Whether a nav item is the page at path (with its query). */
export function isCurrent(item: Pick<NavItem, 'href' | 'also'>, path: string, search: Pick<URLSearchParams, 'get'>): boolean {
	const [base, query] = item.href.split('?');
	if (query) {
		const want = new URLSearchParams(query);
		if (path !== base) return false;
		for (const [k, v] of want.entries()) if (search.get(k) !== v) return false;
		return true;
	}
	if (item.also?.some((a) => path === a || path.startsWith(a + '/'))) return true;
	if (base === '/') return path === '/';
	return path === base || path.startsWith(base + '/');
}

/** Picks the single most specific item that matches, so only one row is selected. */
export function currentHref(items: Pick<NavItem, 'href' | 'also'>[], path: string, search: Pick<URLSearchParams, 'get'>): string | null {
	const hits = items.filter((i) => isCurrent(i, path, search));
	// Exact query matches beat plain prefixes; longer paths beat shorter ones.
	hits.sort((a, b) => Number(b.href.includes('?')) - Number(a.href.includes('?')) || b.href.length - a.href.length);
	return hits[0]?.href ?? null;
}

/** Flattens the sections for the command palette, one per href and label. */
export function destinations(sections: NavSection[], extra: Destination[] = []): Destination[] {
	const out: Destination[] = [];
	const seen = new Set<string>();
	for (const s of sections)
		for (const i of s.items) {
			const key = i.href + i.label;
			if (seen.has(key)) continue;
			seen.add(key);
			out.push({ href: i.href, label: i.label, icon: i.icon, section: s.label ?? t('frame.nav.goTo') });
		}
	for (const d of extra) if (!seen.has(d.href + d.label)) out.push(d);
	return out;
}

/** Ranks places for a typed query: starts-with first, then contains. */
export function filterDestinations(list: Destination[], query: string): Destination[] {
	const q = query.trim().toLowerCase();
	if (!q) return list;
	const scored = list
		.map((d) => {
			const l = d.label.toLowerCase();
			const words = l.split(/\s+/);
			const score = l.startsWith(q) ? 0 : words.some((w) => w.startsWith(q)) ? 1 : l.includes(q) || d.section.toLowerCase().includes(q) ? 2 : -1;
			return { d, score };
		})
		.filter((x) => x.score >= 0);
	scored.sort((a, b) => a.score - b.score);
	return scored.map((x) => x.d);
}

export const SIDEBAR_KEY = 'holyarrs.sidebar';

/** Reads the saved choice; storage may be missing or refuse. */
export function readSidebarPref(storage: Pick<Storage, 'getItem'> | undefined): SidebarPref {
	try {
		return storage?.getItem(SIDEBAR_KEY) === 'collapsed' ? 'collapsed' : 'expanded';
	} catch {
		return 'expanded';
	}
}

/** Saves the choice; a refusal only means it lasts this visit. */
export function writeSidebarPref(storage: Pick<Storage, 'setItem'> | undefined, pref: SidebarPref): void {
	try {
		storage?.setItem(SIDEBAR_KEY, pref);
	} catch {
		// Private windows may refuse storage.
	}
}

export const SIDEBAR_SHUT_KEY = 'holyarrs.sidebar.shut';

/** Reads which menu sections were folded; anything unreadable means all open. */
export function readShutSections(storage: Pick<Storage, 'getItem'> | undefined): string[] {
	try {
		const v: unknown = JSON.parse(storage?.getItem(SIDEBAR_SHUT_KEY) ?? '[]');
		return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
	} catch {
		return [];
	}
}

/** Saves the folded sections; a refusal only means they last this visit. */
export function writeShutSections(storage: Pick<Storage, 'setItem'> | undefined, ids: string[]): void {
	try {
		storage?.setItem(SIDEBAR_SHUT_KEY, JSON.stringify(ids));
	} catch {
		// Private windows may refuse storage.
	}
}

/** What a folded section still has to say: its rows' counts added up, their worst dot, and both in words for its name. */
export function sectionNews(items: NavItem[]): { count: number; dot: boolean | 'bad'; words: string } {
	const counted = items.filter((i) => (i.badge ?? 0) > 0);
	const dot = items.some((i) => i.dot === 'bad') ? 'bad' : items.some((i) => i.dot);
	return {
		count: counted.reduce((n, i) => n + (i.badge ?? 0), 0),
		dot,
		words: counted.map((i) => `, ${i.badgeLabel ?? i.badge}`).join('') + (dot ? t('frame.sidebar.needsAttentionComma') : '')
	};
}

/** Maps a viewport width onto the three shell layouts. */
export function shellMode(width: number): ShellMode {
	return width < 768 ? 'phone' : width < 1120 ? 'tablet' : 'desktop';
}

/** Where the logo goes: Home, which every signed-in person may use (members see their own shelves). */
export function homeHref(): string {
	return '/';
}

function downloadsBadge(input: NavInput): Pick<NavItem, 'badge' | 'badgeLabel' | 'ring'> {
	const a = input.active;
	if (a && a.count > 0) return { badge: a.count, badgeLabel: t('frame.nav.active', { n: a.count, percent: a.percent }), ring: a.percent };
	return { badge: input.decisions, badgeLabel: t(input.decisions === 1 ? 'frame.nav.decideOne' : 'frame.nav.decide', { n: input.decisions }) };
}
