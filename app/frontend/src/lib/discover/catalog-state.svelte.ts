// The Explore page's catalog filters: what is picked, kept in the address.

import { goto } from '$app/navigation';
import { GENRES } from './genres.ts';
import { emptyFilter, filtering, parseFilter, writeFilter, type CatalogFilter } from './catalog.ts';
import type { ExploreType } from './explore-type.ts';
import type { Genre } from './genres.ts';

export interface CatalogCtx {
	readonly type: ExploreType;
	/** The address as it is now, shallow changes included. */
	here: () => Pick<URL, 'href'> & { searchParams: Pick<URLSearchParams, 'get'> };
	/** The genre page that is open, if any: filtering from it starts from its genre. */
	readonly genre: Genre | null;
	/** The streaming services this person picked, and their region. */
	readonly services: { ids: number[]; region: string };
	/** Called once a filter change is in the address, to start at the top. */
	changed: () => void;
}

export function createCatalog(ctx: CatalogCtx) {
	let filter = $state<CatalogFilter>(parseFilter(ctx.here().searchParams));
	const on = $derived(ctx.type !== 'music' && filtering(filter));
	/** The genres a filter can name: a tab's own, movie genres under All. */
	const genres = $derived(ctx.type === 'shows' ? GENRES.show : GENRES.movie);
	const picked = $derived(ctx.genre && !filtering(filter) ? { ...emptyFilter(), with: [String(ctx.genre.id)] } : filter);

	return {
		get type() {
			return ctx.type;
		},
		get filter() {
			return filter;
		},
		get on() {
			return on;
		},
		get services() {
			return ctx.services;
		},
		get genres() {
			return genres;
		},
		/** What the panel starts from. */
		get picked() {
			return picked;
		},
		set(f: CatalogFilter) {
			filter = f;
			const url = new URL(ctx.here().href);
			writeFilter(url.searchParams, f);
			url.searchParams.delete('genre');
			void goto(url, { replace: true, shallow: true, reset: false });
			ctx.changed();
		},
		/** A new tab keeps the filters but the genres, whose ids differ between movies and shows. */
		switchTab(url: URL, type: ExploreType) {
			filter = { ...filter, with: [], without: [] };
			if (type !== 'music') writeFilter(url.searchParams, filter);
		}
	};
}
