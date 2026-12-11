// The Downloads page in two sections, Queue and History, with the header strip's totals, the speed graph and the facts of a row's details panel. Pure, so it can be tested.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import type { ImportRecord } from './types.ts';
import { didFail, stageOf, statusWord } from './status-tabs.ts';
import { failReason, filesGone, placedPath, statusDetail } from './imports.ts';
import { size } from './size.ts';
import { PROBLEM_KEY, problem, waitingForFiles } from './problem.ts';
import { quality } from './columns.ts';
import type { DownloadRow } from '../core/types.ts';
import { dateTime } from '../core/format.ts';

type Bits = Pick<DownloadRow, 'phase' | 'state' | 'progress'>;

export type BarTone = 'go' | 'done' | 'queued' | 'held' | 'bad';

export interface Totals {
	/** Bytes per second across every download. */
	speed: number;
	/** Bytes per second sent out across every download. */
	up: number;
	/** Seconds until the whole Queue is in at today's speed (0 means unknown). */
	eta: number;
	/** Bytes the Queue still has to fetch. */
	left: number;
}

export interface Fact {
	label: string;
	value: string;
}

/** Done, seeding and failed downloads; everything else is in the Queue. */
export function inHistory(r: Bits): boolean {
	const s = stageOf(r);
	return s === 'done' || s === 'seeding' || s === 'failed';
}

/** Colours a row: blue taking in data, checking or importing, green done or seeding, grey queued, amber paused or stalled, red a problem. */
export function barTone(r: Bits): BarTone {
	switch (stageOf(r)) {
		case 'queued':
			return 'queued';
		case 'paused':
		case 'stalled':
			return 'held';
		case 'decide':
		case 'failed':
			return 'bad';
		case 'done':
		case 'seeding':
			return 'done';
	}
	return 'go';
}

/** Bytes a download still has to fetch. */
const left = (r: Pick<DownloadRow, 'size' | 'progress'>) => Math.max(0, (r.size || 0) * (1 - Math.max(0, Math.min(1, r.progress || 0))));

/** A download with an open decision reads as Review, unless it is still moving, already Review, or waiting for its files to arrive (the importer tries again on its own). */
export function showsReview(r: Pick<DownloadRow, 'phase' | 'active' | 'text'>, hasDecision: boolean): boolean {
	return hasDecision && !r.active && r.phase !== 'needs_a_decision' && !waitingForFiles(r);
}

/** A row taking in data right now. A queued, paused, stalled or finished row has no speed of its own, whatever the Downloader last said. */

export function moving(r: Pick<DownloadRow, 'phase' | 'state' | 'progress' | 'speed' | 'active'>): boolean {
	return r.active && r.speed > 0 && stageOf(r) === 'downloading';
}

/** Adds up the Queue for the header strip. */
export function totals(queue: Pick<DownloadRow, 'phase' | 'state' | 'size' | 'progress' | 'speed' | 'up_speed' | 'active'>[]): Totals {
	const speed = queue.reduce((n, r) => n + (moving(r) ? r.speed : 0), 0);
	const rest = queue.reduce((n, r) => n + left(r), 0);
	const up = queue.reduce((n, r) => n + (moving(r) ? (r.up_speed ?? 0) : 0), 0);
	return { speed, up, left: rest, eta: speed > 0 && rest > 0 ? Math.round(rest / speed) : 0 };
}

/** What finished today and this month, from the rows on the page. */
export function historyTotals(rows: Pick<DownloadRow, 'size' | 'finished_at' | 'updated_at' | 'phase' | 'state' | 'progress'>[], now = new Date()): { today: number; month: number } {
	let today = 0;
	let month = 0;
	for (const r of rows) {
		if (didFail(r) || (stageOf(r) !== 'done' && stageOf(r) !== 'seeding')) continue;
		const at = new Date(r.finished_at || r.updated_at);
		if (Number.isNaN(at.getTime()) || at.getFullYear() !== now.getFullYear() || at.getMonth() !== now.getMonth()) continue;
		month += r.size || 0;
		if (at.getDate() === now.getDate()) today += r.size || 0;
	}
	return { today, month };
}

/** The Downloads search: title, episode, Release name, Downloader and the quality read from the name. */
export function matches(r: Pick<DownloadRow, 'name' | 'title' | 'covers' | 'album' | 'downloader' | 'downloader_kind'>, q: string): boolean {
	const s = q.trim().toLowerCase();
	if (!s) return true;
	return [r.title, r.name, r.covers, r.album, r.downloader, r.downloader_kind, quality(r.name)].some((v) => v?.toLowerCase().includes(s));
}

/** A History row's text and whether it reads as a failure. A replaced failure is quiet: it says Failed but is no longer a problem. */
export function historyStatus(r: DownloadRow, im: ImportRecord | undefined): { text: string; bad: boolean; still?: string; held?: boolean; quiet?: boolean } {
	const s = stageOf(r);
	// A client item has no import, so its word is the client's own state.
	if (r.client_item) {
		const why = s === 'failed' ? r.text?.trim() : '';
		return { text: why ? t('downloads.fact.colon', { word: statusWord(r), why }) : statusWord(r), bad: s === 'failed' };
	}
	if (s === 'failed' || didFail(r)) {
		// A replaced failure keeps the reason it had under Problems (missing articles, say).
		const p = s === 'failed' ? null : problem({ ...r, replaced: false });
		const why = failReason(im) ?? (statusDetail(r, im) || (r.phase === 'vanished' ? t('downloads.detail.removed') : p && PROBLEM_KEY[p.text] ? t(PROBLEM_KEY[p.text]) : ''));
		const text = why ? t('downloads.fact.failedWhy', { why }) : t('downloads.fact.failed');
		return s === 'failed' ? { text, bad: true } : { text, bad: false, quiet: true };
	}
	// Let go because another app took the files: not done, the title is wanted again.
	if ((s === 'done' || s === 'seeding') && filesGone(im)) return { text: t('downloads.step.filesGone'), bad: false, held: true };
	// Imported, but the Downloader still holds it: HolyArrs tries the clear again.
	if (r.clear_waiting) return { text: t('downloads.row.imported'), bad: false, still: t('downloads.row.stillIn', { app: r.downloader }) };
	return { text: s === 'seeding' || r.seeding ? t('downloads.fact.doneSeeding') : t('downloads.fact.done'), bad: false };
}

/** The details panel as label and value pairs, only those with a value. */
export function facts(r: DownloadRow, im: ImportRecord | undefined): Fact[] {
	const more = statusDetail(r, im);
	const target = placedPath(im);
	const source = im?.Plan?.[0]?.source_file;
	const out: [string, string | undefined][] = [
		[t('downloads.fact.name'), r.name],
		[t('downloads.fact.status'), more ? `${statusWord(r)} · ${more}` : statusWord(r)],
		[t('downloads.fact.size'), r.size ? size(r.size) : ''],
		[t('downloads.fact.downloader'), r.downloader],
		[t('downloads.fact.path'), target],
		[t('downloads.fact.source'), source],
		[t('downloads.fact.added'), dateTime(r.started_at)],
		[t('downloads.fact.completed'), dateTime(r.finished_at)],
		[t('downloads.fact.version'), r.version && r.version !== 'Main' ? r.version : '']
	];
	return out.filter((x): x is [string, string] => !!x[1]).map(([label, value]) => ({ label, value }));
}

