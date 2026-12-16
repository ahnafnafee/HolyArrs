// Search's plain-words answer and its filters (#1222). The words are asked when they describe a title; the filters (years, a lowest rating, kinds left out) are asked with or without words, for movies and shows. Filters live in the address so Back restores them.
import { api } from '#lib/core/api.ts';
import { describes, plainPath, type PlainAnswer } from './search-plain.ts';
import { filterCount, filterQuery, noFilters, readFilters, type SearchFilters } from './search-filters.ts';

export function createSearchFiltered(o: { here: () => { searchParams: { get(k: string): string | null } }; run: () => void }) {
	let filters = $state<SearchFilters>(readFilters(o.here()));
	let answer = $state<PlainAnswer | null>(null);
	let busy = $state(false);
	return {
		get filters() {
			return filters;
		},
		get on() {
			return filterCount(filters) > 0;
		},
		get answer() {
			return answer;
		},
		get busy() {
			return busy;
		},
		/** Whether the filters apply to scope (movies and shows only). */
		applies(scope: string) {
			return scope === 'all' || scope === 'movie' || scope === 'show';
		},
		/** Takes the filters from an address (Back, a link); whether they changed. */
		load(url: { searchParams: { get(k: string): string | null } }) {
			const f = readFilters(url);
			const changed = JSON.stringify(f) !== JSON.stringify(filters);
			filters = f;
			return changed;
		},
		set(f: SearchFilters) {
			filters = f;
			o.run();
		},
		clear() {
			this.set(noFilters());
		},
		/** Asks for q: described words, filters, or both. The latest search wins. */
		ask(q: string, scope: string, isLatest: () => boolean) {
			answer = null;
			busy = false;
			const on = this.on && this.applies(scope);
			if (!(on || (q && describes(q)))) return;
			busy = true;
			api.get<PlainAnswer>(plainPath(q) + (on ? filterQuery(filters, scope) : ''))
				.then((r) => {
					if (isLatest()) answer = r;
				})
				.catch(() => {})
				.finally(() => {
					if (isLatest()) busy = false;
				});
		}
	};
}
