import { redirect, type Load } from '@sveltejs/kit';
import { to } from '#lib/core/paths.ts';

// There is no page at /music itself: a typed link opens the Music library, the same way /library opens a shelf.
export const load: Load = ({ url }) => {
	const next = new URL(url);
	next.searchParams.set('kind', 'artist');
	redirect(307, to('/library') + next.search + next.hash);
};
