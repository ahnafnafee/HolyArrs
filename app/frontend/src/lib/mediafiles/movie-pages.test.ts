import { beforeEach, describe, expect, it, vi } from 'vitest';
import { noFilter } from './table.ts';

const requested: string[] = [];
let pageSeq = 0;

vi.mock('../core/api.ts', async () => {
	const actual = await vi.importActual<typeof import('../core/api.ts')>('../core/api.ts');
	return {
		...actual,
		api: {
			...actual.api,
			alone: vi.fn(async (path: string) => {
				requested.push(path);
				const url = new URL('http://localhost' + path);
				if (url.searchParams.get('mode') === 'facets') {
					const folder = Number(url.searchParams.get('folder') || 0);
					const term = url.searchParams.get('q') || '';
					const total = term ? 1 : folder ? 2 : 5;
					return {
						counts: {
							status: { all: total, have: total, missing: 0, better: 0 },
							kept: { any: total, on: total, off: 0, later: 0 },
							askers: {},
							series: {},
							folders: { 10: total },
							resolutions: {},
							codecs: {},
							subs: 0,
							watched: 0,
							mine: 0,
							copies: 0,
							length: 0
						},
						askers: [],
						missing_count: 1,
						better_count: 0
					};
				}
				pageSeq++;
				return {
					entries: [],
					offset: 0,
					entry_total: 5,
					matched_titles: 5,
					kind_total: 5,
					view: 'view-' + pageSeq
				};
			})
		}
	};
});

const { MoviePages, movieGridQuery } = await import('./movie-pages.svelte.ts');

function facetRequests() {
	return requested.filter((p) => new URL('http://localhost' + p).searchParams.get('mode') === 'facets');
}

describe('MoviePages facets caching across sorts and filters', () => {
	beforeEach(() => {
		requested.length = 0;
		pageSeq = 0;
	});

	it('keeps facets without refetching when sort, direction or grouping changes', async () => {
		const movies = new MoviePages(() => undefined);
		const scope = '1 en owner  |true,true,true,false';
		const qAdded = movieGridQuery(
			{ kind: 'movie', filter: noFilter, q: '', sort: { key: 'added', dir: 'desc' }, groupSets: false, missingMode: 'off' },
			[]
		);
		movies.reset(qAdded, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);

		expect(facetRequests()).toHaveLength(1);
		expect(movies.facets?.counts.status.all).toBe(5);

		const qName = movieGridQuery(
			{ kind: 'movie', filter: noFilter, q: '', sort: { key: 'name', dir: 'asc' }, groupSets: false, missingMode: 'off' },
			[]
		);
		movies.reset(qName, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);

		const qGrouped = movieGridQuery(
			{ kind: 'movie', filter: noFilter, q: '', sort: { key: 'year', dir: 'desc' }, groupSets: true, missingMode: 'on' },
			[]
		);
		movies.reset(qGrouped, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);

		expect(facetRequests()).toHaveLength(1);
		const firstParams = new URL('http://localhost' + facetRequests()[0]).searchParams;
		for (const ignored of ['sort', 'dir', 'group', 'missing', 'complete', 'view', 'offset', 'limit', 'locate', 'letter']) {
			expect(firstParams.has(ignored), ignored).toBe(false);
		}
		expect(movies.facets?.counts.status.all).toBe(5);
	});

	it('refetches facets when filter, search, scope or refresh revision changes', async () => {
		const movies = new MoviePages(() => undefined);
		const scope = '1 en owner  |true,true,true,false';
		const base = movieGridQuery(
			{ kind: 'movie', filter: noFilter, q: '', sort: { key: 'added', dir: 'desc' }, groupSets: false, missingMode: 'off' },
			[]
		);
		movies.reset(base, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);
		expect(facetRequests()).toHaveLength(1);
		expect(movies.facets?.counts.status.all).toBe(5);

		const byFolder = movieGridQuery(
			{ kind: 'movie', filter: { ...noFilter, folder: 10 }, q: '', sort: { key: 'added', dir: 'desc' }, groupSets: false, missingMode: 'off' },
			[]
		);
		movies.reset(byFolder, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);
		expect(facetRequests()).toHaveLength(2);
		expect(new URL('http://localhost' + facetRequests()[1]).searchParams.get('folder')).toBe('10');
		expect(movies.facets?.counts.status.all).toBe(2);

		const bySearch = movieGridQuery(
			{ kind: 'movie', filter: noFilter, q: 'alien', sort: { key: 'added', dir: 'desc' }, groupSets: false, missingMode: 'off' },
			[]
		);
		movies.reset(bySearch, scope);
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);
		expect(facetRequests()).toHaveLength(3);
		expect(new URL('http://localhost' + facetRequests()[2]).searchParams.get('q')).toBe('alien');
		expect(movies.facets?.counts.status.all).toBe(1);

		await movies.read(0, undefined, true);
		await movies.loadFacets(movies.revision);
		expect(facetRequests()).toHaveLength(4);

		movies.reset(bySearch, '2 en member  |true,true,true,false');
		await movies.read(0, undefined, false);
		await movies.loadFacets(movies.revision);
		expect(facetRequests()).toHaveLength(5);
	});
});
