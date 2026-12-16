// What an import did, folded into its download's row on the Downloads table. There is no separate Imports list: the Importing chip shows imports in progress, Done the placed ones, Problems the failed ones.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import type { ImportRecord } from './types.ts';
import { stageOf } from './status-tabs.ts';
import type { DownloadRow } from '../core/types.ts';

export interface ImportFacts {
	/** "Added to the Library (no extra space used)", "2 of 3 files added to the Library". */
	how: string;
	/** The Library folder it went to ("Se7en (1995)"), when known. */
	where: string;
}

/** Keeps the newest import of every download. */
export function byDownload(imports: ImportRecord[]): Map<number, ImportRecord> {
	const out = new Map<number, ImportRecord>();
	for (const im of imports) {
		const id = im.DownloadID;
		if (!id) continue;
		const had = out.get(id);
		if (!had || im.ID > had.ID) out.set(id, im);
	}
	return out;
}

// One full line per way a file was placed; plain words, no "hardlink".
const methodWords: Record<string, string> = {
	get hardlink() { return t('downloads.import.hardlink'); },
	get move() { return t('downloads.import.move'); },
	get copy() { return t('downloads.import.copy'); },
	get reflink() { return t('downloads.import.reflink'); },
	get symlink() { return t('downloads.import.symlink'); }
};

/** The last folder of a path, never the whole path. */
export function folder(path: string | undefined): string {
	const parts = (path ?? '').split(/[\\/]+/).filter(Boolean);
	return parts.length > 1 ? parts[parts.length - 2] : '';
}

/**
 * Where an import puts its files: the one file's path, or for several files
 * (an album's tracks, a season's episodes) the folder they share, so an album
 * never reads as its first track. '' when no file has a target.
 */
export function placedPath(im: ImportRecord | undefined): string {
	const paths = [...new Set((im?.Plan ?? []).map((p) => p.target_path).filter((p): p is string => !!p))];
	if (paths.length < 2) return paths[0] ?? '';
	return commonFolder(paths);
}

/** The folder an import put its files in (a single file's own folder); '' when none. */
export function placedFolder(im: ImportRecord | undefined): string {
	const paths = [...new Set((im?.Plan ?? []).map((p) => p.target_path).filter((p): p is string => !!p))];
	return paths.length ? commonFolder(paths) : '';
}

/** The folder every path sits in (with its separator style), '' when they share only the root. */
export function commonFolder(paths: string[]): string {
	const sep = paths[0].includes('\\') && !paths[0].includes('/') ? '\\' : '/';
	const split = paths.map((p) => p.split(/[\\/]/).slice(0, -1));
	const out: string[] = [];
	for (let i = 0; split.every((parts) => i < parts.length && parts[i] === split[0][i]); i++) out.push(split[0][i]);
	// Sharing only a root ('/', 'C:', '\\server') says nothing useful, so it counts as no folder.
	const named = out.filter(Boolean);
	const root = /^[a-z]:$/i.test(named[0] ?? '') || (out[0] === '' && out[1] === '') ? 1 : 0;
	return named.length > root ? out.join(sep) : '';
}

/** How and where an import put the files; null when nothing was placed. */
export function placed(im: ImportRecord | undefined): ImportFacts | null {
	const res = im?.Result ?? [];
	const ok = res.filter((r) => r.outcome === 'placed');
	if (!ok.length) return null;
	const ways = [...new Set(ok.map((r) => r.placed_by ?? ''))];
	const wanted = res.filter((r) => r.outcome !== 'skipped').length;
	const one = ways.length === 1 ? methodWords[ways[0]] : undefined;
	const how = im?.State === 'partly_done' && wanted > ok.length ? t('downloads.import.partly', { ok: ok.length, wanted }) : (one ?? t('downloads.import.placed'));
	const first = im?.Plan?.find((p) => p.source_file === ok[0].source_file) ?? im?.Plan?.find((p) => p.target_path);
	return { how, where: folder(first?.target_path) };
}

// An older version left the Downloader's "not found" error instead of the gone mark.
const notFound = /no such file or directory|cannot find the (file|path)/i;

/** filesGone: another app took every file before the import could read it. */
export function filesGone(im: ImportRecord | undefined): boolean {
	const res = (im?.Result ?? []).filter((r) => r.outcome !== 'skipped');
	return res.length > 0 && res.every((r) => r.outcome === 'gone' || (r.outcome === 'failed' && notFound.test(r.error ?? '')));
}

/** Why an import failed in a few words; null when it did not fail. */
export function failReason(im: ImportRecord | undefined): string | null {
	if (!im || im.State !== 'failed') return null;
	const err = im.Result?.find((r) => r.error)?.error?.trim();
	// The server says it in English: show it in the picked language first, then shorten it.
	const said = err ? serverWords(err) : '';
	if (said) return said.length > 80 ? `${said.slice(0, 77)}…` : said;
	return t('downloads.import.noFile');
}

/** The short line after a row's status word: what an import in progress is doing, why it failed, or a seeding torrent's ratio. Empty when the word says it all. */
export function statusDetail(r: Pick<DownloadRow, 'phase' | 'state' | 'progress' | 'ratio' | 'refused_why' | 'cleanup_wait' | 'processing' | 'processing_note'>, im: ImportRecord | undefined): string {
	const stage = stageOf(r);
	if ((stage === 'done' || stage === 'seeding' || stage === 'decide') && filesGone(im)) return t('downloads.detail.filesGone');
	if (stage === 'importing') {
		// Bytes are in; the Downloader verifies, repairs and unpacks (Usenet).
		if (r.phase === 'downloading') return t('downloads.detail.unpacking');
		if (r.processing) return r.processing_note ?? '';
		if (r.phase === 'waiting_to_import') return t('downloads.detail.upNext');
		return t('downloads.detail.placing');
	}
	if (stage === 'failed' || stage === 'decide') {
		const why = failReason(im);
		if (why) return t('downloads.detail.importFailed', { why });
		// Failed also covers these two; the line says which.
		if (r.phase === 'vanished') return t('downloads.detail.removed');
		// A refused import says why in the importer's words, as History does.
		if (r.phase === 'import_refused') return r.refused_why ? serverWords(r.refused_why) : t('downloads.detail.noMatch');
	}
	if ((stage === 'done' || stage === 'seeding') && r.cleanup_wait?.length) return cleanupHold(r.cleanup_wait);
	if (stage === 'seeding' && typeof r.ratio === 'number') return t('downloads.detail.ratio', { ratio: r.ratio.toFixed(2) });
	return '';
}

/** Remove after seeding waits for these episodes of a partly done import; a long list shows the first four and a count. */
export function cleanupHold(eps: string[]): string {
	const shown = eps.slice(0, 4).join(', ') + (eps.length > 4 ? ` +${eps.length - 4}` : '');
	return t('downloads.detail.cleanupHold', { eps: shown });
}
