<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SearchFiltersButton } from '#lib/discover/index.ts';
	import { partsNow } from '#lib/mediafiles/index.ts';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import type { ComponentProps } from 'svelte';

	type Filters = ComponentProps<typeof SearchFiltersButton>;
	let { options, scope, onscope, filtersApply, filters, onfilters }: { options: ComponentProps<typeof SegmentedControl>['options']; scope: Filters['kind']; onscope: (s: any) => void; filtersApply: boolean; filters: Filters['value']; onfilters: (f: any) => void } = $props();
</script>

{#if options.length > 2 || filtersApply}
<div class="types" class:wait={!partsNow.answer && !partsNow.failed} data-pin-pills>
	<div class="pillbox" class:many={options.length >= 5}>
		{#if options.length > 2}<SegmentedControl {options} value={scope} fit label={t('discover.search.lookIn')} testid="search-scope" onchange={onscope} />{/if}
		<div class="filter-seg" class:off={!filtersApply} inert={!filtersApply}><SearchFiltersButton value={filters} kind={scope} onchange={onfilters} /></div>
	</div>
</div>
{/if}

<style>
	/* The same floating glass pill as Explore's type switch, with Filters as its last segment (the joined bar of Explore and New & Popular). */
	.types { display: flex; justify-content: center; align-items: center; flex-wrap: wrap; pointer-events: none; }
	/* The tabs depend on which parts are on: nothing shows until that is known, so the bar appears once, whole. */
	.types.wait { visibility: hidden; }
	@media (max-width: 767px) { .types { top: calc(8px + 48px + var(--s-2)); } }
	.pillbox { pointer-events: auto; display: flex; align-items: stretch; flex: 0 1 auto; min-width: 0; max-width: 100%; background: color-mix(in srgb, var(--surface-2) 70%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); border-radius: var(--r-btn); box-shadow: 0 10px 30px color-mix(in srgb, var(--shade, #000) 28%, transparent), 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); transition: transform var(--bar-glide); transform-origin: top center; }
	:global(html[data-look='minimal']) .pillbox { background: var(--surface-2); -webkit-backdrop-filter: none; backdrop-filter: none; box-shadow: 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); }
	.pillbox :global(.ui-seg) { flex: 1 1 auto; min-width: 0; overflow: auto hidden; scrollbar-width: none; background: transparent !important; box-shadow: none !important; -webkit-backdrop-filter: none !important; backdrop-filter: none !important; transform: none !important; }
	.pillbox :global(.ui-seg::-webkit-scrollbar) { display: none; }
	.filter-seg { position: relative; display: flex; align-items: center; flex: none; padding-block: 3px; padding-inline: 6px 3px; margin-inline-start: 2px; }
	/* Filters fit movies and shows only: elsewhere the button dims in place, so the tabs never slide. */
	.filter-seg.off { opacity: .35; }
	.filter-seg.off :global(.cnt) { visibility: hidden; }
	.filter-seg::before { content: ''; position: absolute; inset-inline-start: 0; top: 50%; width: 1px; height: 18px; transform: translateY(-50%); background: color-mix(in srgb, var(--text) 18%, transparent); }
	.pillbox > .filter-seg:first-child { margin-inline-start: 0; padding: 3px; } .pillbox > .filter-seg:first-child::before { display: none; }
	@media (max-width: 767px) { .pillbox { flex: 1 1 auto; } .types :global(.ui-seg) { display: flex; width: 100%; } .types :global(.ui-seg button) { padding: 4px 8px; gap: 5px; } }
	@media (prefers-reduced-motion: reduce) { .pillbox { transition: none; } }
	@media (max-width: 479px) { .pillbox.many :global(.ui-seg button) { padding: 4px 5px; font-size: 13px; } .pillbox.many :global(.ui-seg button .icon), .pillbox.many :global(.ui-seg button svg) { display: none; } }
	/* Narrow phones: the words stay (they say more than the icons), the icons go, so every tab keeps breathing room. */
	@media (max-width: 419px) { .types :global(.ui-seg button) { padding: 4px 5px; font-size: 13px; } .types :global(.ui-seg button .icon), .types :global(.ui-seg button svg) { display: none; } }
	@media (max-width: 379px) { .pillbox.many :global(.ui-seg button) { padding: 4px 3px; font-size: 12px; } }
</style>
