import type { TitleView } from '../core/types.ts';
import type { MoviePages, MovieSelection } from './movie-pages.svelte.ts';
import { forLater } from './table.ts';

function selectionOf(t: TitleView) {
	return { id: t.id, kind: t.kind, name: t.name, later: forLater(t), copy: t.copy?.protected ? undefined : t.copy };
}

export class LibrarySelection {
	active = $state(false);
	ids = $state.raw(new Set<number>());
	#movies = $state.raw<MovieSelection[]>([]);

	rows(shown: TitleView[], paged: boolean) {
		return paged
			? this.#movies.filter(t => this.ids.has(t.id)).map(t => ({ ...t, kind: 'movie' }))
			: shown.filter(t => this.ids.has(t.id)).map(selectionOf);
	}
	clear(active = false) {
		this.active = active;
		this.ids = new Set();
		this.#movies = [];
	}
	toggle(id: number, page: TitleView[]) {
		const next = new Set(this.ids);
		if (next.has(id)) next.delete(id);
		else {
			next.add(id);
			const t = page.find(row => row.id === id);
			if (t && !this.#movies.some(row => row.id === id)) this.#movies = [...this.#movies, selectionOf(t)];
		}
		this.ids = next;
	}
	async all(shown: TitleView[], movies?: MoviePages) {
		if (!movies) {
			this.ids = new Set(shown.map(t => t.id));
			return;
		}
		const rows = await movies.selectAll();
		if (!rows || !this.active) return;
		this.#movies = rows;
		this.ids = new Set(rows.map(t => t.id));
	}
}
