<script lang="ts">
	// The Filters pill beside Genres, and the panel it opens.
	import Icon from '#lib/ui/Icon.svelte';
	import CatalogFilters from './CatalogFilters.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { createCatalog } from './catalog-state.svelte.ts';

	let { catalog }: { catalog: ReturnType<typeof createCatalog> } = $props();
	let open = $state(false);
</script>

<button class="trigger filter-btn" type="button" aria-haspopup="dialog" onclick={() => (open = true)}><Icon name="sliders" size={16} /><span>{t('discover.catalog.filters')}</span></button>
<CatalogFilters bind:open value={catalog.picked} genres={catalog.genres} services={catalog.services.ids.length} onapply={catalog.set} />

<style>
	.filter-btn { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
	.filter-btn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	/* Phones: the glyph alone, so the tabs and Genres keep their room. */
	@media (max-width: 599px) { button.trigger.filter-btn { width: 44px; justify-content: center; padding: 0; } .filter-btn span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); } }
</style>
