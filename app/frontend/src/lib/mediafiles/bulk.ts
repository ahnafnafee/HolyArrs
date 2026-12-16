// Shapes and helpers for removing or relinking several Library titles at once.

export type BulkFail = { title_id: number; name: string; error: string };

export type BulkRemove = {
	plans: { title_id: number; name: string }[];
	files: number;
	subtitles: number;
	bytes: number;
	kept: Record<string, number>;
	protected: string[];
	active_downloads: number;
	holding_days: number;
	delete_at_once: boolean;
	hands_off: boolean;
	applied: number;
	failed: BulkFail[];
};

export type RelinkCopy = {
	title_id: number;
	name: string;
	kind: string;
	version_id: number;
	label: string;
	folder: string;
	missing: number;
	folders: { folder: string; found: number }[];
	pick: string;
	why?: 'none' | 'some' | 'several' | 'shared';
};

export type RelinkResult = { title_id: number; version_id: number; folder: string; name: string; found: number; error?: string };

// Why a file stays on disk, as the message key for each reason the server gives.
const keptKeys: Record<string, string> = {
	found: 'mediafiles.bulk.keptFound',
	look_only: 'mediafiles.bulk.keptLook',
	missing: 'mediafiles.bulk.keptMissing',
	error: 'mediafiles.bulk.keptError',
	protected: 'mediafiles.bulk.keptProtected'
};

// The kept files by reason, biggest first; "kept" (files not chosen for deleting) is not a reason to list.
export function bulkKeptLines(kept: Record<string, number>): { key: string; n: number }[] {
	return Object.entries(kept)
		.filter(([r, n]) => n > 0 && keptKeys[r])
		.map(([r, n]) => ({ key: keptKeys[r], n }))
		.sort((a, b) => b.n - a.n);
}

// The links to send: each ticked copy with the folder chosen for it.
export function relinkLinks(copies: RelinkCopy[], ticked: Record<string, boolean>, chosen: Record<string, string>) {
	return copies
		.filter((c) => ticked[relinkKey(c)] && chosen[relinkKey(c)])
		.map((c) => ({ title_id: c.title_id, version_id: c.version_id, folder: chosen[relinkKey(c)] }));
}

export const relinkKey = (c: { title_id: number; version_id: number }) => `${c.title_id}:${c.version_id}`;
