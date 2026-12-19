<script lang="ts">
	// The Filters segment at the end of the type pill, and the panel it opens.
	import Icon from '#lib/ui/Icon.svelte';
	import CatalogFilters from './CatalogFilters.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { writeFilter } from './catalog.ts';

	import type { CatalogFilter } from './catalog.ts';
	import type { Genre } from './genres.ts';

	/** What the button needs of a catalog: Explore's, or Search's filters in the same shape. */
	type CatalogLike = { on: boolean; filter: CatalogFilter; picked: CatalogFilter; genres: Genre[]; type: string; services: { ids: unknown[] }; set: (f: CatalogFilter) => void };
	let { catalog, musicGenres = [], sections, lean = false, count: given }: { catalog: CatalogLike; /** Only these sections in the panel (default all). */ sections?: string[]; /** Search's own options only: no sort, status, no-score or votes. */ lean?: boolean; /** The count to show, when the catalog's own would be wrong. */ count?: number; musicGenres?: { key: string; name: string; href: string; art: string; images?: string[]; hue: number }[] } = $props();
	let open = $state(false);
	/** How many filters are on (0 when none). */
	const count = $derived.by(() => {
		if (given !== undefined) return given;
		if (!catalog.on) return 0;
		const q = new URLSearchParams();
		writeFilter(q, catalog.filter);
		return q.size;
	});
</script>

<button class="trigger filter-btn" class:on={count > 0} type="button" aria-haspopup="dialog" onclick={() => (open = true)}><Icon name="sliders" size={16} /><span class="word">{t('discover.catalog.filters')}</span>{#if count > 0}<span class="cnt">{count}</span>{/if}</button>
<CatalogFilters bind:open value={catalog.picked} genres={catalog.genres} type={catalog.type} services={catalog.services.ids.length} {musicGenres} {sections} {lean} onapply={catalog.set} />

<style>
	/* An icon segment: same height and corner as the tabs beside it; the word is for screen readers. */
	.filter-btn { display: inline-flex; align-items: center; justify-content: center; gap: 6px; white-space: nowrap; min-width: 32px; min-height: 32px; padding: 0 8px; border-radius: calc(8px * var(--radius-scale, 1)); background: transparent; color: var(--text-muted); transition: color var(--dur-fast) var(--ease-out), background-color var(--dur-fast) var(--ease-out); }
	.filter-btn.on { background: var(--seg-thumb); color: var(--text); box-shadow: 0 1px 2px rgb(0 0 0 / 12%), 0 0 0 .5px rgb(0 0 0 / 4%); }
	@media (hover: hover) { .filter-btn:hover { color: var(--text); } }
	.filter-btn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	.cnt { display: inline-grid; place-items: center; min-width: 16px; height: 16px; padding: 0 4px; border-radius: 8px; background: var(--text); color: var(--bg, #111); font: 700 12px/1 var(--font-ui); }
	@media (pointer: coarse) { .filter-btn { min-width: 40px; min-height: 40px; } }
</style>
