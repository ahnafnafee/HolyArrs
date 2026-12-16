// My Stuff: the titles the person follows (an approved request follows) or watched. The filter's choice is remembered per person on this device.
import { untrack } from 'svelte';
import { api } from '../core/api.ts';
import type { TitleView } from '../core/types.ts';
import { refreshWatched, watchedNow } from './watched.svelte.ts';
import type { WatchedIndex } from './watched.ts';

const key = (me: number | undefined) => `holyarrs.library.mine.${me ?? 0}`;

export function rememberMine(me: number | undefined, on: boolean, store: Pick<Storage, 'setItem'> = localStorage): void {
	try {
		store.setItem(key(me), on ? '1' : '0');
	} catch {
		// Remembering is optional when storage is unavailable.
	}
}

// Words in the address that set how the Library looks, not which titles it shows.
const looks = ['kind', 'sort', 'dir', 'group', 'missing', 'layout'];

/** Whether My Stuff was left on. An address that names its own filters is shown as it is. */
export function remembersMine(p: Pick<URLSearchParams, 'keys'>, me: number | undefined, store: Pick<Storage, 'getItem'> = localStorage): boolean {
	try {
		return [...p.keys()].every((k) => looks.includes(k)) && store.getItem(key(me)) === '1';
	} catch {
		return false;
	}
}

/** Unfollowing takes a title out, also one they once requested; what they watched stays. */
export const isMine = (t: Pick<TitleView, 'id'>, followed: ReadonlySet<number>, seen: WatchedIndex): boolean => followed.has(t.id) || seen.movies.has(t.id) || !!seen.shows[t.id];

/** What the Library's Watched and My Stuff filters read. Call while the page starts. */
export function createLibraryMarks(seesAnyone: () => boolean) {
	let followed = $state<Set<number> | null>(null);
	// Titles anybody watched, for the owner's and admins' filter; null while watch history is off or unread.
	let anyone = $state<Set<number> | null>(null);
	const test = (t: TitleView) => isMine(t, followed!, watchedNow.ix);
	$effect(() => {
		untrack(() => {
			void refreshWatched();
			void api.get<{ follows: { title_id?: number }[] }>('/my/follows').then((r) => (followed = new Set((r.follows ?? []).flatMap((f) => (f.title_id ? [f.title_id] : [])))), () => {});
		});
	});
	// Read at most once a minute.
	let anyoneAt = 0;
	$effect(() => {
		if (!seesAnyone() || Date.now() - anyoneAt < 60_000) return;
		anyoneAt = Date.now();
		void api.get<{ enabled: boolean; titles: number[] }>('/library/watched-by-anyone').then((r) => (anyone = r.enabled ? new Set(r.titles ?? []) : null), () => {});
	});
	return {
		get mine() {
			return followed ? test : undefined;
		},
		get anyone() {
			return anyone;
		}
	};
}
