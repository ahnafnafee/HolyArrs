// Search's Filters sheet (#1222): one year or a range of years, a rating range, and genres to include or leave out. They live in the address (yf, yt, rmin, rmax, g, no) so Back restores them, and go to the server as year_from, year_to, min_rating, max_rating, genres and without.
/** A genre's TMDB English name, or 'Anime' (animation first made in Japanese). */
export type GenreValue = string;

export interface SearchFilters {
	yearFrom: number | null;
	yearTo: number | null;
	minRating: number | null;
	maxRating: number | null;
	genres: GenreValue[];
	without: GenreValue[];
}

/** One step of a genre chip: tap to include, again to leave out, again to clear. */
export type GenreState = 'in' | 'out' | null;

const MIN_YEAR = 1870;
const MAX_YEAR = 2100;
const NAME = /^[A-Za-z][A-Za-z &-]{1,30}$/;

export function noFilters(): SearchFilters {
	return { yearFrom: null, yearTo: null, minRating: null, maxRating: null, genres: [], without: [] };
}

function yearOf(v: string | null): number | null {
	const n = Number(v);
	return v && Number.isInteger(n) && n >= MIN_YEAR && n <= MAX_YEAR ? n : null;
}
function ratingOf(v: string | null): number | null {
	const n = Number(v);
	return v && Number.isInteger(n) && n >= 1 && n <= 10 ? n : null;
}
function names(v: string | null): string[] {
	return [...new Set((v ?? '').split(',').map((x) => x.trim()).filter((x) => NAME.test(x)))];
}

/** The filters in an address; odd values are dropped. A genre both in and out counts as in. */
export function readFilters(url: { searchParams: { get(k: string): string | null } }): SearchFilters {
	const p = url.searchParams;
	const genres = names(p.get('g'));
	const without = names(p.get('no')).filter((x) => !genres.includes(x));
	let min = ratingOf(p.get('rmin') ?? p.get('rating'));
	let max = ratingOf(p.get('rmax'));
	if (max === 10) max = null;
	if (min && max && min > max) [min, max] = [max, min];
	return { yearFrom: yearOf(p.get('yf')), yearTo: yearOf(p.get('yt')), minRating: min, maxRating: max, genres, without };
}

/** Writes f into url (removing what is unset). */
export function writeFilters(url: URL, f: SearchFilters): URL {
	const set = (k: string, v: string | null) => (v ? url.searchParams.set(k, v) : url.searchParams.delete(k));
	set('yf', f.yearFrom ? String(f.yearFrom) : null);
	set('yt', f.yearTo ? String(f.yearTo) : null);
	set('rmin', f.minRating ? String(f.minRating) : null);
	set('rmax', f.maxRating ? String(f.maxRating) : null);
	url.searchParams.delete('rating');
	set('g', f.genres.length ? f.genres.join(',') : null);
	set('no', f.without.length ? f.without.join(',') : null);
	return url;
}

/** How many filters are set, for the button's count. */
export function filterCount(f: SearchFilters): number {
	return (f.yearFrom || f.yearTo ? 1 : 0) + (f.minRating || f.maxRating ? 1 : 0) + f.genres.length + f.without.length;
}

/** A genre's state in f. */
export function genreState(f: SearchFilters, g: GenreValue): GenreState {
	return f.genres.includes(g) ? 'in' : f.without.includes(g) ? 'out' : null;
}

/** f with g moved one step: none → in → out → none. */
export function stepGenre(f: SearchFilters, g: GenreValue): SearchFilters {
	const s = genreState(f, g);
	const genres = f.genres.filter((x) => x !== g);
	const without = f.without.filter((x) => x !== g);
	if (s === null) genres.push(g);
	else if (s === 'in') without.push(g);
	return { ...f, genres, without };
}

/** The server's query for the filters; kind narrows to movies or shows. */
export function filterQuery(f: SearchFilters, kind?: string): string {
	const p = new URLSearchParams();
	if (f.yearFrom) p.set('year_from', String(f.yearFrom));
	if (f.yearTo) p.set('year_to', String(f.yearTo));
	if (f.minRating) p.set('min_rating', String(f.minRating));
	if (f.maxRating) p.set('max_rating', String(f.maxRating));
	if (f.genres.length) p.set('genres', f.genres.join(','));
	if (f.without.length) p.set('without', f.without.join(','));
	if (filterCount(f) && (kind === 'movie' || kind === 'show')) p.set('kind', kind);
	const s = p.toString();
	return s ? `&${s}` : '';
}
