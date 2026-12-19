// History Filter window: the steps grouped as the window lists them, and the member and indexer picks the address can hold (?member=1,2 and ?source=3,4).
import type { IconName } from '#lib/ui/Icon.svelte';
import type { EventRecord } from '../core/types.ts';

/** The step keys of searchSteps, grouped the way the Event pane lists them. */
export const stepGroups: { id: 'downloads' | 'library' | 'requests' | 'other'; steps: { key: string; icon: IconName }[] }[] = [
	{ id: 'downloads', steps: [{ key: 'sent', icon: 'upload' }, { key: 'downloaded', icon: 'download' }, { key: 'imported', icon: 'library' }, { key: 'upgraded', icon: 'refresh' }, { key: 'stalled', icon: 'clock' }, { key: 'failed', icon: 'alert' }] },
	{ id: 'library', steps: [{ key: 'added', icon: 'plus' }, { key: 'renamed', icon: 'pencil' }, { key: 'deleted', icon: 'trash' }, { key: 'subtitles', icon: 'subtitle' }] },
	{ id: 'requests', steps: [{ key: 'asked', icon: 'requests' }, { key: 'approved', icon: 'check' }, { key: 'declined', icon: 'declined' }] },
	{ id: 'other', steps: [{ key: 'reported', icon: 'info' }, { key: 'decide', icon: 'waiting' }, { key: 'system', icon: 'settings' }] }
];

/** Whole numbers from a comma list in the address, no repeats. */
export function idList(v: string | null | undefined): number[] {
	return [...new Set((v ?? '').split(',').map(Number).filter((n) => Number.isInteger(n) && n > 0))];
}

/** Keeps an Event made by one of the picked members. */
export function memberMatches(e: Pick<EventRecord, 'Actor'>, members: number[]): boolean {
	if (!members.length) return true;
	return e.Actor?.kind === 'user' && e.Actor.id != null && members.includes(e.Actor.id);
}

/** Keeps an Event that names one of the picked Indexers. */
export function indexerMatches(e: Pick<EventRecord, 'Data'>, names: string[]): boolean {
	if (!names.length) return true;
	const d = (e.Data ?? {}) as Record<string, unknown>;
	const have = [d.source_name, d.indexer, d.source].filter((v): v is string => typeof v === 'string').map((v) => v.toLowerCase());
	return names.some((n) => have.includes(n.toLowerCase()));
}

/** One picked id switched on or off in a comma list. */
export function toggleId(ids: number[], id: number): string | undefined {
	const next = ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
	return next.length ? next.join(',') : undefined;
}
