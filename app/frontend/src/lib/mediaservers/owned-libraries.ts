// Libraries counted as owned: a Plex, Jellyfin or Emby server's movie and TV libraries whose titles show as had, without HolyArrs holding the files.
import { t, tn } from '#lib/core/i18n/i18n.svelte.ts';
import { ago } from '#lib/core/format.ts';
import type { MediaServerView } from './types.ts';

/** One library as GET /media-servers/{id}/libraries lists it. */
export interface OwnedLibrary {
	key: string;
	title: string;
	kind: 'movie' | 'show' | 'music';
	count?: number;
	owned?: boolean;
}

/** What the server's last owned read found. */
export interface OwnedSummary {
	movies: number;
	shows: number;
	read_at?: string;
}

/** The server kinds whose libraries can count as owned; every one of them works the same way. */
export const ownsKind = (kind: MediaServerView['kind']): boolean => kind === 'plex' || kind === 'jellyfin' || kind === 'emby' || kind === 'silo';

/** The libraries that can count as owned: movies and TV, never music. */
export const ownableLibraries = (libs: OwnedLibrary[]): OwnedLibrary[] => libs.filter((l) => l.kind === 'movie' || l.kind === 'show');

/** The keys to send: the libraries switched on, in the server's order. */
export const ownedKeys = (libs: OwnedLibrary[], on: Record<string, boolean>): string[] => ownableLibraries(libs).filter((l) => on[l.key]).map((l) => l.key);

/** One line on the last read: "412 movies, 38 shows · 5m ago", or that none was made yet. */
export function ownedSummaryWords(s: OwnedSummary | undefined, now = Date.now()): string {
	if (!s?.read_at) return t('mediaservers.owned.notRead');
	const when = ago(s.read_at, now);
	const what = `${tn('welcome.server.count.movie', s.movies)}, ${tn('welcome.server.count.show', s.shows)}`;
	return when ? `${what} · ${when}` : what;
}
