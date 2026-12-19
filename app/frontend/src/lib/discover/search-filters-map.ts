// Search's filters (year range, rating range, genre names) in the catalog panel's shape, and back, so Search opens the same Filters panel as Explore.
import { emptyFilter, type CatalogFilter } from './catalog.ts';
import { GENRES, type Genre } from './genres.ts';
import type { SearchFilters } from './search-filters.ts';
import { noFilters } from './search-filters.ts';

/** Anime is not a TMDB genre: it gets an id of its own so the panel can carry it. */
export const ANIME_ID = 1;

/** The genres the panel offers for a tab: that tab's TMDB list (under All, movies' plus the show-only Kids and Reality), and Anime. Names set on another tab stay in so they can be cleared. */
export function panelGenres(kind: string | undefined, names: string[], anime: string): Genre[] {
	const list = kind === 'show' ? GENRES.show : kind === 'movie' ? GENRES.movie : [...GENRES.movie, ...GENRES.show.filter((g) => g.id === 10762 || g.id === 10764)];
	const out: Genre[] = [...list, { id: ANIME_ID, name: anime, en: 'Anime' }];
	let extra = 900000;
	for (const n of names) if (!out.some((g) => g.en === n)) out.push(known(n) ?? { id: extra++, name: n, en: n });
	return out.sort((a, b) => a.name.localeCompare(b.name));
}
function known(en: string): Genre | undefined {
	return [...GENRES.movie, ...GENRES.show].find((g) => g.en === en);
}

const idOf = (en: string, genres: Genre[]) => String(genres.find((g) => g.en === en)?.id ?? en);
const nameOf = (id: string, genres: Genre[]) => genres.find((g) => String(g.id) === id)?.en ?? id;

export function toCatalog(f: SearchFilters, genres: Genre[]): CatalogFilter {
	return {
		...emptyFilter(),
		with: f.genres.map((g) => idOf(g, genres)),
		without: f.without.map((g) => idOf(g, genres)),
		from: f.yearFrom ? `${f.yearFrom}-01-01` : '',
		to: f.yearTo ? `${f.yearTo}-12-31` : '',
		min: f.minRating ?? 0,
		max: f.maxRating ?? 10
	};
}

export function fromCatalog(c: CatalogFilter, genres: Genre[]): SearchFilters {
	const year = (d: string) => (d ? Number(d.slice(0, 4)) || null : null);
	// Search takes whole ratings: a half step rounds up for the lowest, and 10 means no ceiling.
	let min = Math.round(c.min) || null;
	let max = c.max >= 10 ? null : Math.round(c.max) || null;
	if (min && max && min > max) [min, max] = [max, min];
	return { ...noFilters(), yearFrom: year(c.from), yearTo: year(c.to), minRating: min, maxRating: max, genres: c.with.map((g) => nameOf(g, genres)), without: c.without.map((g) => nameOf(g, genres)) };
}
