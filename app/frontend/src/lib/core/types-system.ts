// API keys, the update check and hides (split from types.ts for its size cap).

export interface ApiKey {
	id: number;
	label: string;
	hint: string;
	created_at: string;
	last_used_at?: string;
	scopes?: string[];
	mcp_groups?: string[];
}

export interface UpdateInfo {
	on: boolean;
	feed: string;
	checked_at?: string;
	latest?: string;
	newer: boolean;
	link?: string;
	no_release?: boolean;
	problem?: string;
	version: string;
}

/** One hide from GET /api/v1/hidden: a title (tmdb_id, name) or a genre, for everyone (user_id 0) or one person. */
export interface Hide {
	id: number;
	kind: 'movie' | 'show';
	tmdb_id?: string;
	genre?: string;
	name?: string;
	user_id: number;
	created_at: string;
}
