import { t } from '#lib/core/i18n/i18n.svelte.ts';
import type { IconName } from '#lib/ui/Icon.svelte';
export type SearchScope = 'all' | 'show' | 'movie' | 'music' | 'people';

/** The slice of a Library title the "In your Library" row reads. */
export type LibraryHit = {
	kind: string;
	slots?: { state: string; download?: { active?: boolean } | null }[] | null;
	show?: { seasons: { number: number }[]; missing: number } | null;
	artist?: { albums: number; missing: number } | null;
};

const scopes: SearchScope[] = ['all', 'people', 'movie', 'show', 'music'];

/** Reads ?kind=; anything unknown is All. */
export function readScope(v: string | null): SearchScope {
	return scopes.includes(v as SearchScope) ? (v as SearchScope) : 'all';
}

/** Writes ?q= and ?kind= (left out for All). */
export function scopeAddress(current: Pick<URL, 'href'>, scope: SearchScope, term: string): URL {
	const url = new URL(current.href);
	const q = term.trim();
	if (q) url.searchParams.set('q', q);
	else url.searchParams.delete('q');
	if (scope === 'all') url.searchParams.delete('kind');
	else url.searchParams.set('kind', scope);
	return url;
}

/** The address a discover page reads its query parameters from: the shallow one the kit keeps, else the browser's own while it is on the same page (after Back the kit can mount on the bare path while the address bar still has shallow parameters). */
export function searchAddress<U extends { pathname: string }>(url: U, shallow: U | null | undefined, browser: string | undefined): U | URL {
	if (shallow) return shallow;
	if (!browser) return url;
	try {
		const own = new URL(browser);
		return own.pathname === url.pathname ? own : url;
	} catch {
		return url;
	}
}

export const RECENT_MAX = 8;
export const recentKey = (user: string | number | undefined) => `holyarrs.search.recent.${user ?? 'anon'}`;

/** Puts q first, drops a same-words duplicate and keeps RECENT_MAX. */
export function addRecent(list: string[], q: string): string[] {
	const t = q.trim();
	if (!t) return list;
	return [t, ...list.filter((x) => x.toLowerCase() !== t.toLowerCase())].slice(0, RECENT_MAX);
}

/** Parses a stored list, tolerating anything broken. */
export function readRecent(raw: string | null): string[] {
	try {
		const v = JSON.parse(raw ?? '[]');
		return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string').slice(0, RECENT_MAX) : [];
	} catch {
		return [];
	}
}

/** Takes the first hits of each group in turn (the lookups answer best first). */
export function topMatches<T>(groups: T[][], max = 6): T[] {
	const out: T[] = [];
	for (let i = 0; out.length < max && groups.some((g) => i < g.length); i++) {
		for (const g of groups) if (i < g.length && out.length < max) out.push(g[i]);
	}
	return out;
}

/** Search words that are one title id ("tmdb:1399", "tvdb:121361", "tvmaze:82", "imdb:tt0944947", also "tmdbid:" and the like), as the server reads them. */
export function isIDTerm(term: string): boolean {
	return /^\s*(tmdb|tvdb|tvmaze)(id)?\s*:\s*\d+\s*$|^\s*imdb(id)?\s*:\s*tt\d+\s*$/i.test(term);
}

/** Splits a trailing year off search words, as the server does: "Strike 2017" and "Strike (2017)" are Strike of 2017. A year alone stays words. */
export function splitYear(term: string): { name: string; year: number } | null {
	const m = /^(.*\S)[\s([-]+\(?(\d{4})\)?\]?$/.exec(term.trim());
	const year = m ? Number(m[2]) : 0;
	return m && year >= 1870 && year <= 2099 ? { name: m[1].replace(/[\s([-]+$/, ''), year } : null;
}

/** Puts hits whose name is exactly the typed words first ("drake" gives Drake before Vera Drake), keeping the interleaved order otherwise. Words that end in a year also count a hit of that name and year ("Strike 2017" gives Strike of 2017). Exact hits deeper in a group are pulled up, one per group. */
export function rankTop<T extends { name: string; year?: number }>(groups: T[][], term: string, max = 6): T[] {
	const want = term.trim().toLocaleLowerCase();
	const split = splitYear(want);
	const exact = (c: T) => {
		const n = c.name.trim().toLocaleLowerCase();
		return !!want && (n === want || (!!split && n === split.name && c.year === split.year));
	};
	// One exact hit per group, so a dozen same-named bands cannot crowd out the rest.
	const first = groups.map((g) => g.find(exact)).filter((c): c is T => !!c);
	const rest = topMatches(groups.map((g) => g.filter((c) => !first.includes(c))), max);
	return [...first, ...rest].slice(0, max);
}

/** A Library card's state line in Search: "Downloading", "Missing 2 episodes", or what is kept ("4 seasons · up to date"). */
export function libraryNote(hit: LibraryHit, fallback = ''): string {
	if ((hit.slots ?? []).some((s) => s.download?.active || s.state === 'downloading' || s.state === 'importing')) return t('discover.searchAddress.downloading');
	if (hit.kind === 'show' && hit.show) {
		if (hit.show.missing > 0) return hit.show.missing === 1 ? t('discover.searchAddress.missingEpisodeOne') : t('discover.searchAddress.missingEpisodeOther', { n: hit.show.missing });
		const seasons = hit.show.seasons.filter((s) => s.number > 0).length;
		return seasons === 1 ? t('discover.searchAddress.seasonOneUpToDate') : t('discover.searchAddress.seasonOtherUpToDate', { n: seasons });
	}
	if (hit.kind === 'artist' && hit.artist) {
		if (hit.artist.missing > 0) return hit.artist.missing === 1 ? t('discover.searchAddress.missingTrackOne') : t('discover.searchAddress.missingTrackOther', { n: hit.artist.missing });
		return hit.artist.albums === 1 ? t('discover.searchAddress.albumOneUpToDate') : t('discover.searchAddress.albumOtherUpToDate', { n: hit.artist.albums });
	}
	return fallback;
}

/** The Search tabs with their words and icons; the page leaves out the parts that are off. */
export function scopeTabs(): { value: SearchScope; label: string; icon: IconName }[] {
	return [
		{ value: 'all', label: t('discover.search.all'), icon: 'grid' },
		{ value: 'people', label: t('discover.search.people'), icon: 'people' },
		{ value: 'movie', label: t('discover.search.movies'), icon: 'film' },
		{ value: 'show', label: t('discover.search.tvShows'), icon: 'tv' },
		{ value: 'music', label: t('discover.search.music'), icon: 'music' }
	];
}

// The Browse sections' headings come from the server in English; known ones show in the app's language.
const sectionKeys: Record<string, string> = { genres: 'discover.searchSections.genres', moods: 'discover.searchSections.moods', stories: 'discover.searchSections.stories', worlds: 'discover.searchSections.worlds', eras: 'discover.searchSections.eras', world: 'discover.searchSections.world', collections: 'discover.searchSections.collections' };
export const searchSectionTitle = (s: { id: string; title: string }) => (sectionKeys[s.id] ? t(sectionKeys[s.id]) : s.title);
