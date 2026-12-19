// The picture each Movies and TV genre tile wears: the backdrop Search's Browse grid uses for that genre, read once per tab and shared by every picker.
import { api } from '#lib/core/api.ts';
import { fitTile } from '#lib/core/tmdb-image.ts';
import { browsePath, browseSectionPath, tileHue, type BrowseAnswer, type BrowseSectionAnswer } from './search-browse.ts';
import type { Genre } from './genres.ts';

let browseArt = $state<Record<string, Record<string, string>>>({});

/** Reads the pictures for a tab once; later calls do nothing. */
export async function loadBrowseArt(t: string) {
	if (t !== 'movies' && t !== 'shows') return;
	if (browseArt[t]) return;
	browseArt = { ...browseArt, [t]: {} };
	try {
		// The same tiles Search's Browse grid shows: its first answer, then its Genres section. Worlds is read too: it holds the pictures the combined TV genres fall back on.
		const [a, more, worlds] = await Promise.all([api.get<BrowseAnswer>(browsePath(t)), api.get<BrowseSectionAnswer>(browseSectionPath(t, 'genres')).catch(() => null), api.get<BrowseSectionAnswer>(browseSectionPath(t, 'worlds')).catch(() => null)]);
		const art: Record<string, string> = {};
		for (const x of [...(a.tiles ?? []), ...(more?.tiles ?? []), ...(worlds?.tiles ?? [])]) {
			if (x.mood || !x.backdrop) continue;
			const src = fitTile(x.backdrop, 130, false);
			art[`id:${x.genre}`] ??= src;
			art[`name:${x.genre_name.toLowerCase()}`] ??= src;
			art[`name:${x.name.toLowerCase()}`] ??= src;
		}
		browseArt = { ...browseArt, [t]: art };
		// Fetched ahead into the browser's cache, so the tiles are filled the first time a picker opens.
		for (const src of new Set(Object.values(art))) new Image().src = src;
	} catch {
		// No art: the tiles keep their colour.
	}
}

// Genres Browse has no tile of their own (TMDB's combined TV genres) borrow a picture from the closest Browse tiles, tried in order.
const genreArtAlias: Record<string, string[]> = {
	'action & adventure': ['action', 'adventure', 'treasure hunts'],
	'sci-fi & fantasy': ['sci-fi', 'science fiction', 'fantasy', 'space', 'fantasy worlds', 'parallel worlds'],
	'science fiction': ['sci-fi', 'space'],
	fantasy: ['fantasy worlds', 'medieval'],
	'war & politics': ['war', 'politics', 'world war ii', 'cold war'],
	war: ['world war ii', 'cold war'],
	'tv movie': ['drama'],
	history: ['victorian era', 'ancient worlds', 'medieval']
};
function genreArt(art: Record<string, string> | undefined, id: number, name: string): string {
	if (!art) return '';
	const n = name.toLowerCase();
	for (const k of [`id:${id}`, `name:${n}`, ...(genreArtAlias[n] ?? []).map((a) => `name:${a}`)]) if (art[k]) return art[k];
	return '';
}

/** The tiles a genre picker shows for a tab: each genre over its picture, in its own colour. */
export function genreTilesFor(t: string, genres: Genre[]) {
	return genres.map((g) => ({ key: String(g.id), name: g.name, href: '', art: genreArt(browseArt[t], g.id, g.en ?? g.name), hue: 0, tint: tileHue(g.en ?? g.name) }));
}
