// My account's WeTrakr card.
import type { WatchlistItem } from './watchlist.ts';

/** One person's WeTrakr sign-in and switches, as GET /api/v1/my/wetrakr answers. */
export interface MyWetrakr {
	allowed: boolean;
	/** The owner added a WeTrakr app key. */
	on: boolean;
	signed_in: boolean;
	username?: string;
	waiting: boolean;
	movies: boolean;
	shows: boolean;
	/** Add my requests to my WeTrakr watchlist. */
	add: boolean;
	checked_at?: string;
	error?: string;
	items: (WatchlistItem & { url?: string })[];
}

/** The code to type at WeTrakr. */
export interface WetrakrDevice {
	user_code: string;
	verification_url: string;
	interval: number;
}

/** The card shows to people allowed to use it, once the owner added a key (or to sign out of an old sign-in). */
export function showWetrakrCard(v: MyWetrakr | null): boolean {
	return !!v && v.allowed && (v.on || v.signed_in);
}

/** Where to type the code: WeTrakr's own address when it sends one, else wetrakr.com/activate. */
export function wetrakrURL(url: string): string {
	return /^https:\/\/([a-z0-9-]+\.)*wetrakr\.com(\/|$)/i.test(url) ? url : 'https://wetrakr.com/activate';
}
