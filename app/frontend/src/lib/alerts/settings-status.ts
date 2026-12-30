import { t } from '#lib/core/i18n/i18n.svelte.ts';

export type Severity = 'info' | 'warning' | 'error';

export interface ServerStatus {
	items: { group: string; page: string; text: string; severity: Severity }[];
	unset: Partial<Record<string, string[]>>;
	known: string[];
	metadata_up?: boolean;
	/** The no-hardlink warnings: item text to Library folder id. */
	no_hardlink?: Record<string, number>;
}

/** A warning or an error: something to fix. An info note only explains, so it lights no dot and no bell (#1192, #1536). */
export const isProblem = (i: { severity: Severity }) => i.severity !== 'info';

export interface Attention {
	text: string;
	href: string;
	group: string;
	severity: Severity;
	/** Set on a no-hardlink warning: the folder "Copying is expected" marks. */
	copiesFolder?: number;
}

export type GroupState = 'ok' | 'attention' | 'unset' | 'unknown';

export interface StatusAnswer {
	items: Attention[];
	unset: Partial<Record<string, string[]>>;
	known: Set<string>;
	metadataUp: boolean;
}

// null means nothing is known.
export function fromServer(a: ServerStatus | null): StatusAnswer {
	return {
		items: (a?.items ?? []).map((i) => ({ group: i.group, href: i.page, text: i.text, severity: i.severity, copiesFolder: a?.no_hardlink?.[i.text] })),
		unset: { ...(a?.unset ?? {}) },
		known: new Set(a?.known ?? []),
		metadataUp: a?.metadata_up !== false
	};
}

// Info items are notes: they never count as needing attention. Pages are summed by href, so the menu can be regrouped without the server.
export function groupState(a: StatusAnswer, hrefs: string[]): { state: GroupState; count: number } {
	const mine = new Set(hrefs);
	const count = a.items.filter((i) => i.severity !== 'info' && mine.has(i.href)).length;
	if (count) return { state: 'attention', count };
	if (Object.values(a.unset).some((hs) => hs?.some((h) => mine.has(h)))) return { state: 'unset', count: 0 };
	if (hrefs.some((h) => a.known.has(h))) return { state: 'ok', count: 0 };
	return { state: 'unknown', count: 0 };
}

export function pageState(a: StatusAnswer, href: string): { state: GroupState; count: number } {
	const count = a.items.filter((i) => i.severity !== 'info' && i.href === href).length;
	if (count) return { state: 'attention', count };
	if (Object.values(a.unset).some((hs) => hs?.includes(href))) return { state: 'unset', count: 0 };
	if (a.known.has(href)) return { state: 'ok', count: 0 };
	return { state: 'unknown', count: 0 };
}

/** Something is broken (an error), not only worth a look: these pages show red, the rest amber. No pages: anywhere in Settings. */
export function isBroken(a: StatusAnswer | null, hrefs?: string[]): boolean {
	return !!a && a.items.some((i) => i.severity === 'error' && (!hrefs || hrefs.includes(i.href)));
}

export function stateWords(s: { state: GroupState; count: number }): string {
	if (s.state === 'attention') return s.count === 1 ? t('alerts.state.oneNeeds') : t('alerts.state.manyNeed', { count: s.count });
	if (s.state === 'unset') return t('alerts.state.unset');
	if (s.state === 'ok') return t('alerts.state.ok');
	return '';
}

// Info items are only notes; the menu dot lights for warnings and errors.
export function needsAttention(a: StatusAnswer | null): boolean {
	return !!a && a.items.some((i) => i.severity !== 'info');
}
