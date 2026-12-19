<script lang="ts">
	// Search's Filters: the same segment and panel as Explore's (CatalogButton), carrying Search's own options (years, score, genres).
	import CatalogButton from './CatalogButton.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { filterCount, type SearchFilters } from './search-filters.ts';
	import { fromCatalog, panelGenres, toCatalog } from './search-filters-map.ts';
	import type { CatalogFilter } from './catalog.ts';

	let { value, kind, onchange }: { value: SearchFilters; kind?: string; onchange: (f: SearchFilters) => void } = $props();
	const genres = $derived(panelGenres(kind, [...value.genres, ...value.without], t('discover.searchFilters.anime')));
	const filter = $derived(toCatalog(value, genres));
	const catalog = $derived({
		on: filterCount(value) > 0,
		filter,
		picked: filter,
		genres,
		type: kind === 'show' ? 'shows' : kind === 'movie' ? 'movies' : 'all',
		services: { ids: [] as number[] },
		set: (f: CatalogFilter) => onchange(fromCatalog(f, genres))
	});
</script>

<CatalogButton {catalog} sections={['genres', 'released', 'score']} lean count={filterCount(value)} />
