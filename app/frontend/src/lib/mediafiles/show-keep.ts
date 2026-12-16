// One model for a show's Keep up to date switch and its season and episode ticks (#1431): what is ticked is what is
// kept. The switch says how much: Fully kept (every season after the specials, and new seasons), Partly kept (some
// ticked, or only new seasons) or Not kept (the show off). The server keeps the show in line with the ticks in one
// step (shows/keep_ticks.go); the old-app API keeps Sonarr's meaning.
import { api } from '#lib/core/api.ts';
import type { TitleView } from '#lib/core/types.ts';
import { keepLook, seasonLook } from './library-state.ts';

// Fully kept: the switch on, every season after the specials ticked with all its episodes, and new seasons kept.
// Not kept: every season (the specials too) and episode unticked, new seasons not kept, and the switch off. Files
// already there stay.
export async function keepWholeShow(t: TitleView, keep: boolean): Promise<void> {
	if (keep) await api.put(`/titles/${t.id}`, { keep_up_to_date: true, new_seasons: 'all', season_choice: 'all' });
	for (const x of t.show?.seasons ?? []) {
		if (x.dropped || (keep && x.number === 0)) continue;
		if (seasonLook(x) !== (keep ? 'on' : 'off') || x.keep_up_to_date !== keep) await api.put(`/titles/${t.id}/seasons/${x.number}`, { keep_up_to_date: keep });
	}
	if (!keep) await api.put(`/titles/${t.id}`, { keep_up_to_date: false, new_seasons: 'none', season_choice: 'none' });
}

// The switch's next step: Fully kept from Not kept or Partly kept (as a tickbox with a dash ticks everything), Not
// kept from Fully kept.
export const nextShowKeep = (t: TitleView): boolean => keepLook(t) !== 'on';

// The show's ticks as one string: per season its number, its switch and how many episodes are kept. When it changes
// for the same show, episode lists already loaded on its page are out of date (the main switch, the ⋯ menu, the season
// picker or another device changed whole seasons), so the page loads them again.
export function ticksKey(t: TitleView | null | undefined): string {
	if (!t || t.kind !== 'show') return '';
	return `${t.id}|${t.keep_up_to_date ? 1 : 0}|` + (t.show?.seasons ?? []).map((x) => `${x.number}:${x.keep_up_to_date ? 1 : 0}:${x.kept ?? 0}`).join(',');
}

// Whether two ticksKey strings are for the same show and differ.
export const ticksMoved = (now: string, was: string): boolean => !!now && !!was && now !== was && now.split('|')[0] === was.split('|')[0];

// A partly kept selection, taken before the show's switch moves to Fully kept or Not kept so the switch's Partly kept
// position can bring it back: the show's new-seasons and season choices, each season's switch and, for a season with
// only some episodes kept, which ones.
export type TickSnapshot = {
	newSeasons: string;
	seasonChoice?: string;
	seasons: { number: number; keep: boolean; episodes?: number[] }[];
};

export async function snapshotTicks(t: TitleView): Promise<TickSnapshot> {
	const seasons: TickSnapshot['seasons'] = [];
	for (const x of t.show?.seasons ?? []) {
		if (x.dropped) continue;
		const look = seasonLook(x);
		if (look !== 'part') {
			seasons.push({ number: x.number, keep: look === 'on' });
			continue;
		}
		const r = await api.get<{ episodes: { id: number; keep_up_to_date?: boolean }[] }>(`/titles/${t.id}/episodes?season=${x.number}`);
		seasons.push({ number: x.number, keep: true, episodes: (r.episodes ?? []).filter((e) => e.keep_up_to_date).map((e) => e.id) });
	}
	return { newSeasons: t.show?.new_seasons ?? 'none', seasonChoice: t.show?.season_choice, seasons };
}

// Puts a selection back: the show on with its earlier choices, then the fully kept seasons, then each partly kept
// season unticked and its episodes ticked one by one, and last the seasons that were off. In this order the show
// always keeps something while the server follows the ticks, so it never goes off part way and wakes empty.
export async function restoreTicks(t: TitleView, snap: TickSnapshot): Promise<void> {
	await api.put(`/titles/${t.id}`, { keep_up_to_date: true, new_seasons: snap.newSeasons, ...(snap.seasonChoice ? { season_choice: snap.seasonChoice } : {}) });
	const on = new Map((t.show?.seasons ?? []).map((x) => [x.number, x.keep_up_to_date]));
	for (const x of snap.seasons) if (x.keep && !x.episodes && !on.get(x.number)) await api.put(`/titles/${t.id}/seasons/${x.number}`, { keep_up_to_date: true });
	for (const x of snap.seasons) {
		if (!x.episodes) continue;
		if (on.get(x.number)) await api.put(`/titles/${t.id}/seasons/${x.number}`, { keep_up_to_date: false });
		for (const id of x.episodes) await api.put(`/episodes/${id}`, { keep_up_to_date: true });
	}
	for (const x of snap.seasons) if (!x.keep && on.get(x.number)) await api.put(`/titles/${t.id}/seasons/${x.number}`, { keep_up_to_date: false });
}
