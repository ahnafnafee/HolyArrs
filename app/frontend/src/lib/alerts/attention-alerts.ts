import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { indexerCheck, indexerCheckOf } from '#lib/core/i18n/server-words.ts';
import { isProblem, type Attention, type StatusAnswer } from './settings-status.ts';
import { markCopiesExpected } from './copies-expected.ts';

export interface PinnedAlert {
	key: string;
	title: string;
	body?: string;
	tone: 'fail' | 'warn' | 'info';
	href: string;
	label: string;
	/** A fix that runs in place (Clear now) instead of the link, or beside it. */
	run?: { label: string; go: () => Promise<void>; beside?: boolean };
}

// Server text looks like "Page: Title: next step". The page prefix is dropped because the button names it.
export function pinned(items: Attention[], pages: { href: string; label: string }[]): PinnedAlert[] {
	return items.map((i) => {
		const label = pages.find((p) => p.href === i.href)?.label ?? t('alerts.fallback.settings');
		let text = i.text.trim();
		const feed = indexerCheck(indexerCheckOf(text));
		if (text.toLowerCase().startsWith(`${label.toLowerCase()}: `)) text = text.slice(label.length + 2);
		const cut = text.indexOf(': ');
		const title = feed?.label ?? upper((cut > 0 ? text.slice(0, cut) : text).replace(/\.$/, ''));
		const body = feed?.message ?? (cut > 0 ? upper(text.slice(cut + 2).replace(/\.$/, '')) : undefined);
		const tone = i.severity === 'error' ? 'fail' : i.severity === 'warning' ? 'warn' : 'info';
		const id = i.copiesFolder;
		const run = id ? { label: t('settings.libraryFolders.copiesExpected'), go: () => markCopiesExpected(id), beside: true } : undefined;
		return { key: `${i.href}|${i.text}`, title, body, tone, href: i.href, label, run };
	});
}

// A word like qBittorrent keeps its own casing.
const upper = (s: string) => (!s || /^.\p{Lu}/u.test(s) ? s : s[0].toUpperCase() + s.slice(1));

const isUpdateText = (text: string) => /newer holyarrs|holyarrs \S+ is out/i.test(text);

/** Shared by the bell count and panel so duplicate update warnings count once. */
export function alertFixes(items: Attention[], pages: { href: string; label: string }[], before: PinnedAlert[] = [], after: PinnedAlert[] = []): PinnedAlert[] {
	const hasUpdate = before.some((b) => b.key === 'update');
	return [...before, ...pinned(items.filter((i) => !(hasUpdate && isUpdateText(i.text))), pages), ...after];
}

/**
 * The Settings rows alerts show: warnings and errors for people who may open Settings.
 * The bell and the panel both take them from here, so the count and the list agree. An info note
 * (like "Details come from your own keys") needs no attention and stays on its own page (#1536).
 * The new-version note is kept: someone with Settings but not Manage library cannot read the update
 * feed, so this is their only way to hear of it; alertFixes drops it when the pinned update row shows.
 */
export function alertItems(answer: StatusAnswer | null, maySee: boolean): Attention[] {
	return maySee ? (answer?.items ?? []).filter((i) => isProblem(i) || isUpdateText(i.text)) : [];
}

/** The number on the bell: the pinned rows the panel shows, plus unread recent alerts. */
export function bellBadge(fixes: PinnedAlert[], unseen: number): number {
	return fixes.length + unseen;
}

/** The bell count turns red only for something to act on: a pinned warning or error, or a new failure. An info row alone (a new version) keeps it grey (#1536). */
export function bellUrgent(fixes: PinnedAlert[], freshFail: boolean): boolean {
	return freshFail || fixes.some((f) => f.tone !== 'info');
}
