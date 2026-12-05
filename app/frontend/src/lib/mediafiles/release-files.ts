import type { ReleaseView } from '#lib/core/types.ts';

/** A torrent's files, read from its .torrent when Choose a release opens the list. */
export interface ReleaseFiles {
	files: { path: string; size: number }[];
	total: number;
	reason?: 'usenet' | 'magnet' | 'grab_limit' | 'key_changed' | 'unreadable' | 'not_torrent';
}

/** How many files a torrent release holds, as its Source says (the API's `files`); 0 when unknown. */
export function fileCount(r: ReleaseView): number {
	const n = (r as ReleaseView & { files?: number }).files;
	return typeof n === 'number' && n > 0 ? n : 0;
}
