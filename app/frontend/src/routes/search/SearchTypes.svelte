<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SearchFiltersButton } from '#lib/discover/index.ts';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import type { ComponentProps } from 'svelte';

	type Filters = ComponentProps<typeof SearchFiltersButton>;
	let { options, scope, onscope, filtersApply, filters, onfilters }: { options: ComponentProps<typeof SegmentedControl>['options']; scope: Filters['kind']; onscope: (s: any) => void; filtersApply: boolean; filters: Filters['value']; onfilters: (f: any) => void } = $props();
</script>

{#if options.length > 2 || filtersApply}
<div class="types" data-pin-pills>
	<div class="pillbox">
		{#if options.length > 2}<SegmentedControl {options} value={scope} label={t('discover.search.lookIn')} testid="search-scope" onchange={onscope} />{/if}
		{#if filtersApply}<div class="filter-seg"><SearchFiltersButton value={filters} kind={scope} onchange={onfilters} /></div>{/if}
	</div>
</div>
{/if}

<style>
	/* The same floating glass pill as Explore's type switch, with Filters as its last segment (the joined bar of Explore and New & Popular). */
	.types { display: flex; justify-content: center; align-items: center; flex-wrap: wrap; pointer-events: none; }
	.pillbox { pointer-events: auto; display: flex; align-items: center; flex: 0 1 auto; min-width: 0; max-width: 100%; background: color-mix(in srgb, var(--surface-2) 70%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); border-radius: var(--r-btn); box-shadow: 0 10px 30px color-mix(in srgb, var(--shade, #000) 28%, transparent), 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); }
	:global(html[data-look='minimal']) .pillbox { background: var(--surface-2); -webkit-backdrop-filter: none; backdrop-filter: none; box-shadow: 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); }
	.pillbox :global(.ui-seg) { flex: 1 1 auto; min-width: 0; background: transparent !important; box-shadow: none !important; -webkit-backdrop-filter: none !important; backdrop-filter: none !important; }
	.filter-seg { position: relative; display: flex; align-items: center; flex: none; padding: 2px 2px 2px 0; margin-inline-start: 4px; }
	.filter-seg::before { content: ''; position: absolute; inset-inline-start: -3px; top: 50%; width: 1px; height: 18px; transform: translateY(-50%); background: color-mix(in srgb, var(--text) 18%, transparent); }
	.pillbox > .filter-seg:first-child { margin-inline-start: 0; padding: 2px; } .pillbox > .filter-seg:first-child::before { display: none; }
	@media (max-width: 767px) { .pillbox { flex: 1 1 auto; } .types :global(.ui-seg) { display: grid; width: 100%; } .types :global(.ui-seg button) { padding: 0 6px; } }
	/* Narrow phones: the words stay (they say more than the icons), the icons go, so five kinds fit in one row; a long word wraps, never cut. */
	@media (max-width: 419px) { .types :global(.ui-seg button) { padding: 0 2px; font-size: 12.5px; } .types :global(.ui-seg button .icon), .types :global(.ui-seg button svg) { display: none; } }
</style>
