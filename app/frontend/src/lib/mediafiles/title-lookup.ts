// Finds the movie, show or artist a title could be, by name or by id.
import { api, isFilling } from '../core/api.ts';
import type { LookupMovie, LookupShow } from '../core/types.ts';
import { showIdOf } from './organise.ts';

export type LookupKind = 'movie' | 'show' | 'artist';

export interface LookupMatch {
	/** The id to send: "tmdb:603", "tvdb:78804", "mbid:<id>". */
	key: string;
	name: string;
	year?: number;
	poster?: string;
	/** The Library title that already is this one. */
	title_id?: number;
}

/** An id that finds a title directly, as shown when a name finds nothing. */
export const lookupIdHint: Record<LookupKind, string> = { movie: 'tmdb:<id>', show: 'tvdb:<id>', artist: 'mbid:<id>' };

type Get = <T>(path: string) => Promise<T>;
interface ArtistAnswer {
	artists: { mbid: string; name: string; disambiguation?: string; image?: string; title_id?: number }[];
	pending?: boolean;
}

/** The lookup's address. The whole text goes along: the server tells a year at the end of a name from a name that ends in one. */
export function lookupPath(kind: LookupKind, term: string, source = ''): string {
	const q = term.trim();
	if (kind === 'artist') return `/artists/lookup?term=${encodeURIComponent(q)}`;
	if (kind === 'show') return `/shows/lookup?term=${encodeURIComponent(q)}${source ? `&source=${encodeURIComponent(source)}` : ''}`;
	return `/titles/lookup?term=${encodeURIComponent(q)}`;
}

/** Looks a title up. An artist name never searched before answers "pending" while the search runs, so it is asked again after each pause. */
export async function lookupMatches(kind: LookupKind, term: string, source = '', get: Get = api.get, waits: number[] = [1500, 2500, 4000, 6000, 9000]): Promise<LookupMatch[]> {
	const path = lookupPath(kind, term, source);
	if (kind === 'artist') {
		let got = await get<ArtistAnswer>(path);
		for (let i = 0; isFilling(got) && i < waits.length; i++) {
			await new Promise((done) => setTimeout(done, waits[i]));
			try {
				got = await get<ArtistAnswer>(path);
			} catch {
				// The next pause asks again; what was found so far stays.
			}
		}
		return got.artists.map((a) => ({ key: `mbid:${a.mbid}`, name: a.disambiguation ? `${a.name} (${a.disambiguation})` : a.name, poster: a.image, title_id: a.title_id }));
	}
	if (kind === 'show') {
		const { shows } = await get<{ shows: LookupShow[] }>(path);
		return shows.map((s) => ({ key: showIdOf(s), name: s.name, year: s.year, poster: s.poster, title_id: s.title_id })).filter((s) => s.key);
	}
	const { movies } = await get<{ movies: LookupMovie[] }>(path);
	return movies.filter((m) => m.ids.tmdb).map((m) => ({ key: `tmdb:${m.ids.tmdb}`, name: m.name, year: m.year, poster: m.poster, title_id: m.title_id }));
}
