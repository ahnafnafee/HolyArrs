// Why a failed row on History's weekly strip failed, in a few plain groups.
import type { EventRecord } from '../core/types.ts';
import { fineCheck } from './history-tabs.ts';
import type { HistoryRow } from './history.ts';

export type FailedWhy = 'rules' | 'mismatch' | 'decide' | 'download' | 'import' | 'indexer' | 'subs' | 'other';

const whys: [RegExp, FailedWhy][] = [
	[/^(stopped_looking|import_rejected)$/, 'rules'],
	[/^needs_decision$/, 'decide'],
	[/^download_/, 'download'],
	[/^(import_failed|file_hold_failed)$/, 'import'],
	[/^search_failed$/, 'indexer'],
	[/^subtitle_/, 'subs']
];

// How the importer starts every reason for a picture smaller than its name claimed: "file is 720p, name said 1080p",
// "file is 1440p (2560x1440), the Release name said 2160p", with or without the Pick rules after it.
const sizeSaid = /^file is \d+p\b.*\bname said \d+p\b/;

/** True when an import_rejected reason says the file was not the size its name said. Other reasons, and missing or odd data, are not. */
export function nameMismatch(e: Pick<EventRecord, 'Kind' | 'Data'>): boolean {
	const reason = e.Kind === 'import_rejected' ? e.Data?.reason : undefined;
	return typeof reason === 'string' && sizeSaid.test(reason);
}

const importOf = (e: EventRecord) => (typeof e.Data?.import_id === 'number' && e.Data.import_id > 0 ? e.Data.import_id : 0);

/** The group of a failed row, read from its newest failure (Events come newest first). */
export function failedWhy(row: HistoryRow): FailedWhy {
	const bad = row.events.find((e) => whys.some(([re]) => re.test(e.Kind)) && !fineCheck(e)) ?? row.head;
	const why = whys.find(([re]) => re.test(bad.Kind))?.[1] ?? 'other';
	if (why !== 'rules' || bad.Kind !== 'import_rejected') return why;
	// A pack writes one rejection per episode in the same import; any of them being a mismatch names the row. An older import's mismatch does not.
	const run = importOf(bad);
	const same = run ? row.events.filter((e) => e.Kind === 'import_rejected' && importOf(e) === run) : [bad];
	return same.some(nameMismatch) ? 'mismatch' : 'rules';
}
