// Followed release groups (#1623): what the page shows and where Add leads.

/** A followed release group. */
export interface FollowedGroup {
	id: number;
	name: string;
	auto_download: boolean;
	releases: number;
	created_at: string;
}

/** A release seen from a followed group; the server never sends its link. */
export interface GroupRelease {
	id: number;
	group_id: number;
	group: string;
	source_id: number;
	source: string;
	name: string;
	protocol: string;
	size: number;
	seeders: number | null;
	published_at: string | null;
	seen_at: string;
	sent_at: string | null;
	waits_until?: string;
	kind: string;
	title_id: number | null;
	title_name: string | null;
	parsed_title: string;
	year?: number;
	season?: number;
	episode?: number;
}

/** The search words for Add: the name the release gives, with its year. Empty when the name gives none. */
export function addWords(r: Pick<GroupRelease, 'parsed_title' | 'year'>): string {
	const name = r.parsed_title.trim();
	if (!name) return '';
	return r.year ? `${name} ${r.year}` : name;
}

/** The search page path for Add. */
export function addPath(r: Pick<GroupRelease, 'parsed_title' | 'year'>): string {
	const w = addWords(r);
	return w ? `/search?q=${encodeURIComponent(w)}` : '';
}

/** A group name compared loosely, as the server does: lower case, letters and digits only. */
export function foldGroup(s: string): string {
	return s.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
}
