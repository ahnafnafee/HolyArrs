import type { NeverAddEntry } from '#lib/requests/index.ts';

// The ids the server blocks on: a movie by its TMDB id, a show by any of these (library show_shared.go).
const blockingIds: Record<string, string[]> = { movie: ['tmdb'], show: ['tvdb', 'tmdb', 'tvmaze', 'imdb'] };

/** The Never-add entries that keep this title out, matched as the server matches them, so an entry brought over from
 * an old app (a show with only a TVDB id) is found and nothing that does not block this title is touched. */
export function neverAddEntries(list: NeverAddEntry[], kind: string, ids: Record<string, string | undefined>): NeverAddEntry[] {
	const keys = blockingIds[kind] ?? [];
	return list.filter((n) => (n.kind || 'movie') === kind && keys.some((k) => !!n.ids?.[k] && ids[k] === n.ids[k]));
}
