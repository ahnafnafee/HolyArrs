// Clean-up rules: saved rules that put titles on the Leaving soon list, and the list itself.

import { t } from '#lib/core/i18n/i18n.svelte.ts';

export type RuleState = 'preview' | 'on' | 'off';

export interface CleanupConditions {
	finished_by?: { people: string[]; days: number };
	last_watched_days?: number;
	added_unwatched_days?: number;
	asked_by?: number[];
	in_collection?: string;
	/** Episode rules: the show's newest this many episodes stay. */
	keep_newest?: number;
}

/** One saved rule, from GET /library/cleanup-rules. */
export interface CleanupRule {
	id: number;
	name: string;
	kind: 'movie' | 'show';
	/** Whole titles, or a show's episodes. */
	applies_to?: 'titles' | 'episodes';
	library_folder_id: number | null;
	conditions: CleanupConditions;
	grace_days: number;
	never_add: boolean;
	plex_label: boolean;
	state: RuleState;
	previewed_at: string | null;
}

export interface RuleList {
	rules: CleanupRule[];
	watch_history: boolean;
	people: { key: string; name: string; server: string }[];
}

/** One title a rule picks; skip says why it is left alone. */
export interface CleanupMatch {
	title_id: number;
	kind: 'movie' | 'show';
	name: string;
	year?: number;
	bytes: number;
	why: string[];
	skip?: string;
}

export interface CleanupPreview {
	matches: CleanupMatch[];
	skipped: CleanupMatch[];
	bytes: number;
	folder_titles: number;
	too_wide: boolean;
	watch_history: boolean;
	/** A media server could not be read for the collection. */
	unread?: boolean;
}

/** One title on the Leaving soon list. */
export interface LeavingTitle {
	id: number;
	kind: 'movie' | 'show';
	name: string;
	year?: number;
	bytes: number;
	why: string[];
	leaves_at: string;
}

/** The editor's fields; a number left empty turns its condition off. */
export interface RuleDraft {
	name: string;
	kind: 'movie' | 'show';
	folder: number | null;
	finished: boolean;
	finishedDays: number;
	people: string[];
	lastWatched: number | null;
	addedUnwatched: number | null;
	askedBy: number[];
	collection: string;
	grace: number;
	neverAdd: boolean;
	plexLabel: boolean;
	state: RuleState;
	/** Kept as saved; the editor does not change them yet. */
	appliesTo?: 'titles' | 'episodes';
	keepNewest?: number;
}

export const emptyDraft = (): RuleDraft => ({
	name: '',
	kind: 'movie',
	folder: null,
	finished: true,
	finishedDays: 30,
	people: [],
	lastWatched: null,
	addedUnwatched: null,
	askedBy: [],
	collection: '',
	grace: 14,
	neverAdd: false,
	plexLabel: false,
	state: 'preview'
});

/** The draft of a saved rule, for editing. */
export function draftOf(r: CleanupRule): RuleDraft {
	const c = r.conditions;
	return {
		name: r.name,
		kind: r.kind,
		folder: r.library_folder_id,
		finished: !!c.finished_by,
		finishedDays: c.finished_by?.days ?? 30,
		people: c.finished_by?.people ?? [],
		lastWatched: c.last_watched_days ?? null,
		addedUnwatched: c.added_unwatched_days ?? null,
		askedBy: c.asked_by ?? [],
		collection: c.in_collection ?? '',
		grace: r.grace_days,
		neverAdd: r.never_add,
		plexLabel: r.plex_label,
		state: r.state,
		appliesTo: r.applies_to,
		keepNewest: c.keep_newest
	};
}

/** The rule the server takes from a draft. */
export function ruleBody(d: RuleDraft) {
	const conditions: CleanupConditions = {};
	if (d.finished) conditions.finished_by = { people: d.people, days: d.finishedDays };
	if (d.lastWatched !== null && Number.isFinite(d.lastWatched)) conditions.last_watched_days = d.lastWatched;
	if (d.addedUnwatched !== null && Number.isFinite(d.addedUnwatched)) conditions.added_unwatched_days = d.addedUnwatched;
	if (d.askedBy.length) conditions.asked_by = d.askedBy;
	if (d.collection.trim()) conditions.in_collection = d.collection.trim();
	if (d.keepNewest !== undefined) conditions.keep_newest = d.keepNewest;
	return { name: d.name.trim(), kind: d.kind, ...(d.appliesTo ? { applies_to: d.appliesTo } : {}), library_folder_id: d.folder, conditions, grace_days: d.grace, never_add: d.neverAdd, plex_label: d.plexLabel, state: d.state };
}

/** A draft can be saved: a name and at least one condition. */
export function draftReady(d: RuleDraft): boolean {
	// An emptied days box is not 0 days: that would pick everything finished up to now.
	if (d.finished && typeof d.finishedDays !== 'number') return false;
	return !!d.name.trim() && Object.keys(ruleBody(d).conditions).length > 0;
}

/** A rule may be turned on within a day of its last preview. */
export function mayTurnOn(r: CleanupRule, now = Date.now()): boolean {
	if (!r.previewed_at) return false;
	const at = Date.parse(r.previewed_at);
	return Number.isFinite(at) && now - at <= 24 * 3600_000;
}

/** The plain words of the conditions a title met. */
export function whyWords(why: string[]): string {
	return why.map((w) => t(`mediafiles.cleanup.why.${w}`)).join(' · ');
}

/** Why a title is left alone, in plain words. */
export function skipWords(skip: string | undefined): string {
	return skip ? t(`mediafiles.cleanup.skip.${skip}`) : '';
}

/** Whole days until a title leaves, never below 0. */
export function daysUntil(at: string, now = Date.now()): number {
	const ms = Date.parse(at) - now;
	return Number.isFinite(ms) ? Math.max(0, Math.ceil(ms / 86_400_000)) : 0;
}

/** The one line that sums up a rule: what it picks and how long it waits. */
export function ruleLine(r: CleanupRule): string {
	const parts: string[] = [];
	const c = r.conditions;
	if (c.finished_by) parts.push(t('mediafiles.cleanup.line.finished', { n: c.finished_by.days }));
	if (c.last_watched_days !== undefined) parts.push(t('mediafiles.cleanup.line.lastWatched', { n: c.last_watched_days }));
	if (c.added_unwatched_days !== undefined) parts.push(t('mediafiles.cleanup.line.addedUnwatched', { n: c.added_unwatched_days }));
	if (c.asked_by?.length) parts.push(t('mediafiles.cleanup.line.askedBy', { n: c.asked_by.length }));
	if (c.in_collection) parts.push(t('mediafiles.cleanup.line.inCollection', { name: c.in_collection }));
	return parts.join(' · ') + ' · ' + t('mediafiles.cleanup.line.grace', { n: r.grace_days });
}
