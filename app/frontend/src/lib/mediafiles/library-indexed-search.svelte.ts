import { api, message } from '../core/api.ts';
import type { Kind } from './library.ts';

// Movies include indexed and display-name matches in their paged read. Other
// libraries still merge indexed IDs with the names available in the browser.
export function libraryIndexedSearch(state: () => { query: string; kind: Kind; revision: number; mounted: boolean; }) {
	let ids = $state.raw(new Set<number>());
	let error = $state('');
	let pending = $state(false);
	$effect(() => {
		const { query, kind, mounted } = state();
		ids = new Set();
		error = '';
		const lookup = mounted && !!query && kind !== 'movie';
		pending = lookup;
		if (!lookup) return;
		const controller = new AbortController();
		const timer = setTimeout(async () => {
			try {
				const result = await api.get<{ titles: { id: number; }[]; }>(`/titles?brief=1&q=${encodeURIComponent(query)}${kind === 'all' ? '' : '&kind=' + kind}`, controller.signal);
				if (!controller.signal.aborted) ids = new Set(result.titles.map(t => t.id));
			} catch (e) {
				if (!controller.signal.aborted) error = message(e);
			} finally {
				if (!controller.signal.aborted) pending = false;
			}
		}, 200);
		return () => { clearTimeout(timer); controller.abort(); };
	});
	return { get ids() { return ids; }, get error() { return error; }, get pending() { return pending; } };
}
