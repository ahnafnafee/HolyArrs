import { tick } from 'svelte';
import { api, ApiError, message } from '../core/api.ts';
import type { TitleView } from '../core/types.ts';
import { libraryAddress } from './library-url.ts';
import { anchorOf, type Anchor, type Entry } from './library-view.ts';
import type { FilterCounts } from './table.ts';

type Heading = { type: 'head'; id: number; name: string; count: number; };
type Page = {
	entries: (TitleView | Heading)[];
	offset: number;
	entry_total: number;
	matched_titles: number;
	kind_total: number;
	view: string;
	letters?: Record<string, number>;
	position?: number;
};

export type MovieSelection = { id: number; name: string; later: boolean; copy?: { file_id: number; version_id: number; }; };
type Facets = { counts: FilterCounts; askers: { id: number; name: string; }[]; missing_count: number; better_count: number; };
type CountsJSON = Omit<FilterCounts, 'askers' | 'series' | 'folders' | 'codecs' | 'resolutions'> & Record<'askers' | 'series' | 'folders' | 'codecs' | 'resolutions', Record<string, number>>;
const numberMap = (m: Record<string, number>) => new Map(Object.entries(m ?? {}).map(([k, v]) => [Number(k), v]));

const FACET_SKIP = new Set(['sort', 'dir', 'group', 'missing', 'complete', 'offset', 'limit', 'locate', 'letter', 'view', 'mode']);

export function movieFacetQuery(query: string) {
	const p = new URLSearchParams(query);
	for (const key of FACET_SKIP) p.delete(key);
	return p.toString();
}

export function movieGridQuery(state: Parameters<typeof libraryAddress>[1], complete: number[]) {
	const p = libraryAddress({ href: 'http://localhost/' }, state).searchParams;
	if (complete.length) p.set('complete', complete.join(','));
	p.set('sort', state.sort.key);
	p.set('dir', state.sort.dir);
	return p.toString();
}

export const MOVIE_PAGE_SIZE = 96;
const windowSize = MOVIE_PAGE_SIZE * 4;

export class MoviePages {
	constructor(private rowTop: (id: number) => number | undefined | null) { }
	facetError = $state('');
	revision = $state(0);
	page = $state.raw<Page | undefined>();
	view = $derived(this.page?.view);
	facets = $state.raw<Facets | undefined>();
	start = $state(0);
	entries = $state.raw<Entry[]>([]);
	titles = $derived(this.entries.flatMap(e => e.type === 'row' ? [e.t] : []));
	#query = '';
	#scope = '';
	#facetQuery = '';
	#generation = 0;
	#facetGeneration = 0;
	#pending = new Map<string, Promise<boolean>>();
	#request = 0;
	#controller = new AbortController();
	#facetController = new AbortController();
	#facetKey = '';
	#pendingFacets?: Promise<void>;
	offsetOf(id: number) {
		const at = this.entries.findIndex(entry => entry.type === 'row' && entry.t.id === id);
		return at < 0 ? undefined : this.start + at;
	}

	titleAt(position: number) {
		const entry = this.entries[Math.max(0, Math.min(this.entries.length - 1, position - this.start))];
		return entry?.type === 'row' ? entry.t.id : undefined;
	}
	async #recover(offset: number) {
		const anchor = anchorOf([...document.querySelectorAll('.library [data-title-id]')], window.innerHeight, null);
		const position = anchor && this.offsetOf(anchor.id);
		this.reset(this.#query, this.#scope);
		return this.read(position ?? offset, anchor?.id, true, anchor ?? undefined);
	}

	reset(query = '', scope = '') {
		const nextFacetQuery = query ? movieFacetQuery(query) : '';
		const keepFacets = !!query && nextFacetQuery === this.#facetQuery && scope === this.#scope;
		this.#controller.abort();
		this.#controller = new AbortController();
		this.#generation++;
		this.#query = query;
		this.#scope = scope;
		this.page = undefined;
		this.start = 0;
		this.entries = [];
		this.#pending.clear();
		if (!keepFacets) {
			this.#facetController.abort();
			this.#facetController = new AbortController();
			this.#facetGeneration++;
			this.#facetQuery = nextFacetQuery;
			this.#facetKey = '';
			this.#pendingFacets = undefined;
			this.facetError = '';
			this.facets = undefined;
		}
	}
	matches(query: string, scope: string) { return query === this.#query && scope === this.#scope; }
	#path(extra: URLSearchParams) {
		return '/library/grid?' + this.#query + '&' + extra;
	}
	async read(offset = 0, locate?: number, refresh = false, recover?: Anchor): Promise<boolean> {
		const pageStart = Math.floor(offset / MOVIE_PAGE_SIZE) * MOVIE_PAGE_SIZE;
		const extra = new URLSearchParams({ offset: String(pageStart) });
		if (locate) extra.set('locate', String(locate));
		if (this.page && !refresh) extra.set('view', this.page.view);
		const key = extra.toString();
		const pending = this.#pending.get(key);
		if (pending) return pending;
		const generation = this.#generation, request = ++this.#request;
		const read = async () => {
			let page: Page;
			try { page = await api.alone<Page>(this.#path(extra), this.#controller.signal); }
			catch (e) {
				if (generation !== this.#generation || request !== this.#request) return false;
				if (!(e instanceof ApiError && e.status === 409 && extra.has('view'))) throw e;
				return this.#recover(offset);
			}
			if (generation !== this.#generation || request !== this.#request) return false;
			if (page.entry_total && page.offset >= page.entry_total) {
				return this.read(page.entry_total - 1, undefined, true, recover);
			}
			const entries: Entry[] = page.entries.map(t => 'type' in t ? { ...t, key: 'h' + t.id } : { type: 'row', key: 'r' + t.id, kind: t.kind, t });
			const same = page.view === this.page?.view && !refresh;
			if (same && page.offset === this.start + this.entries.length) {
				const joined = [...this.entries, ...entries];
				this.entries = joined.slice(-windowSize);
				this.start += joined.length - this.entries.length;
			} else if (same && page.offset + entries.length === this.start) {
				this.start = page.offset;
				this.entries = [...entries, ...this.entries].slice(0, windowSize);
			} else {
				this.entries = entries;
				this.start = page.offset;
			}
			this.page = page;
			if (refresh) this.revision++;
			if (recover) {
				await tick();
				if (generation !== this.#generation || request !== this.#request) return false;
				const index = Math.min(Math.max(0, offset - page.offset), entries.length - 1);
				const fallback = entries[index];
				const top = this.rowTop(recover.id) ?? (fallback?.type === 'row' ? this.rowTop(fallback.t.id) : undefined);
				if (top != null) window.scrollTo({ top: Math.max(0, top - recover.top), behavior: 'instant' });
			}
			return true;
		};
		const task = read().finally(() => { if (generation === this.#generation) this.#pending.delete(key); });
		this.#pending.set(key, task);
		return task;
	}
	loadFacets(revision: number) {
		if (!this.view || !this.#facetQuery) return;
		const key = revision + ':' + this.#facetQuery;
		if (this.#facetKey === key) return this.#pendingFacets;
		this.#facetController.abort();
		this.#facetController = new AbortController();
		const generation = ++this.#facetGeneration;
		this.#facetKey = key;
		this.facetError = '';
		const current = () => generation === this.#facetGeneration && key === this.#facetKey;
		const path = '/library/grid?' + this.#facetQuery + '&mode=facets';
		this.#pendingFacets = api.alone<Omit<Facets, 'counts'> & { counts: CountsJSON; }>(path, this.#facetController.signal).then(reply => {
			if (!current()) return;
			const c = reply.counts;
			this.facets = { ...reply, counts: { ...c, askers: numberMap(c.askers), series: numberMap(c.series), folders: numberMap(c.folders), resolutions: numberMap(c.resolutions), codecs: new Map(Object.entries(c.codecs ?? {})) } };
		}, error => {
			if (!current()) return;
			this.#facetKey = '';
			this.facets = undefined;
			this.facetError = message(error);
		});
		return this.#pendingFacets;
	}
	async selectAll(retry = true): Promise<MovieSelection[] | undefined> {
		const generation = this.#generation, view = this.view;
		if (!view) return;
		try {
			const reply = await api.alone<{ selection: MovieSelection[]; }>(this.#path(new URLSearchParams({ mode: 'ids', view })), this.#controller.signal);
			if (generation === this.#generation && this.view === view) return reply.selection;
		} catch (e) {
			if (generation !== this.#generation) return;
			if (!(retry && e instanceof ApiError && e.status === 409)) throw e;
			if (await this.#recover(this.start)) return this.selectAll(false);
		}
	}
}
