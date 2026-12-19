// The title page's tab rule, shared by movie, show and artist: which tabs there are, and what ?tab= means.
export type TitleTab = 'overview' | 'library' | 'history' | 'settings';
export type TitleTabItem = { v: TitleTab; label: string; count?: string | number; /** A short amber chip, such as "3 failed". */ alert?: string };

export const TAB_NAMES: TitleTab[] = ['overview', 'library', 'history', 'settings'];

/** Who sees which tab. Overview and Library: anyone with an owned title (read-only for requesters). History and Settings: people who manage the library. */
export function visibleTabs(owned: boolean, manage: boolean): TitleTab[] {
	if (!owned) return ['overview'];
	return manage ? TAB_NAMES : ['overview', 'library'];
}

/** The tab named in the address; older links said "episodes" for the Library. null when there is none or it is not one of the tabs. */
export function readTab(search: string): TitleTab | null {
	const v = new URLSearchParams(search).get('tab');
	if (v === 'episodes') return 'library';
	return TAB_NAMES.includes(v as TitleTab) ? (v as TitleTab) : null;
}

/** The address for a tab: the page's usual tab leaves ?tab= out; leaving Overview drops the #h-library landing. */
export function tabUrl(href: string, v: TitleTab, fallback: TitleTab = 'overview'): URL {
	const url = new URL(href);
	if (v === fallback) url.searchParams.delete('tab');
	else url.searchParams.set('tab', v);
	if (v === 'overview' && url.hash === '#h-library') url.hash = '';
	return url;
}

/** The tab to show: the one the address names if this person may see it, else the page's usual one. */
export function pickTab(asked: TitleTab | null, allowed: TitleTab[], fallback: TitleTab): TitleTab {
	return asked && allowed.includes(asked) ? asked : allowed.includes(fallback) ? fallback : allowed[0] ?? 'overview';
}
