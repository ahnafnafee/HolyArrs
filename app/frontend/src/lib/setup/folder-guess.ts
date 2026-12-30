// First run: find the Library folder for each part among the folders HolyArrs can see,
// so the owner of a usual layout (/data/media/movies, or a /movies mount) types nothing.

export type GuessKind = 'movie' | 'show' | 'music';

// The example shown in an empty box: the layout with one shared data folder that the Folders guide uses.
export const folderExample: Record<GuessKind, string> = { movie: '/data/media/movies', show: '/data/media/tv', music: '/data/media/music' };

const names: Record<GuessKind, string[]> = {
	movie: ['movies', 'movie', 'films', 'film'],
	show: ['tv', 'shows', 'tv shows', 'tvshows', 'series'],
	music: ['music']
};

// Paths come back as the server writes them (C:\Media\Movies on Windows): kept as they are, split on either slash.
const leaf = (p: string) => (p.split(/[\\/]/).filter(Boolean).pop() ?? '').toLowerCase();
const parent = (p: string) => p.replace(/[\\/]+$/, '').replace(/[\\/][^\\/]*$/, '');

// The best folder for a part, or '' when none clearly fits.
// here: the folders HolyArrs can see; roots: its starting points (the mounts).
// A folder inside a shared mount wins over a mount of its own, since only the first lets imports hardlink.
// Two equal picks: none, so nothing wrong is filled in.
export function guessFolder(kind: GuessKind, here: string[], roots: string[], taken: string[] = []): string {
	const want = names[kind];
	const hits = [...new Set(here)].filter((p) => p && want.includes(leaf(p)) && !taken.includes(p));
	if (!hits.length) return '';
	const shared = hits.filter((p) => !roots.includes(p));
	const pool = shared.length ? shared : hits;
	// A folder next to a downloads folder, or under one called media, is the usual layout.
	const score = (p: string) => (here.some((h) => parent(h) === parent(p) && leaf(h) === 'downloads') || leaf(parent(p)) === 'media' ? 1 : 0);
	const best = Math.max(...pool.map(score));
	const top = pool.filter((p) => score(p) === best);
	return top.length === 1 ? top[0] : '';
}
