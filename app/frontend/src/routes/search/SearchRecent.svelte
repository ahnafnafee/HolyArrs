<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Chip from '#lib/ui/Chip.svelte';

	let { recent, onpick, onclear }: { recent: string[]; onpick: (q: string) => void; onclear: () => void } = $props();
</script>

<section class="recent" aria-labelledby="recent-h">
	<div class="recent-head">
		<h2 id="recent-h" class="sec">{t('discover.search.recentSearches')}</h2>
		<button type="button" class="clear-all" onclick={onclear}>{t('discover.search.clear')}<span class="sr-only"> {t('discover.search.recentSearches2')}</span></button>
	</div>
	<div class="chips">
		{#each recent as q (q)}<Chip label={q} icon="clock" onclick={() => onpick(q)} />{/each}
	</div>
</section>

<style>
	.sec { margin: 0; font: var(--t-title2); letter-spacing: var(--t-title2-track); }
	.recent { display: flex; flex-direction: column; gap: 12px; }
	/* The same head as a Shelf row: the name at the left, its action at the right edge like See all. */
	.recent-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
	.clear-all { display: inline-flex; align-items: center; min-height: 44px; flex: none; padding: 0; border: 0; border-radius: var(--r-sm); background: none; color: var(--accent-text); font: var(--t-callout); font-weight: 500; cursor: pointer; }
	.clear-all:hover { text-decoration: underline; text-underline-offset: 3px; } .clear-all:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.chips { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
