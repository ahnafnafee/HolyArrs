<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	/** The quiet, row-shaped line shown where rows would be when search or filters hide everything (all Add-ons tabs). */
	let { q = '', onclear, testid = 'addons-nomatch' }: { q?: string; onclear: () => void; testid?: string } = $props();
	const term = $derived(q.trim());
</script>

<p class="ghost" role="status" data-testid={testid}>
	<span>{term ? t('plugins.ghost.search', { q: term }) : t('plugins.ghost.filters')}</span>
	<button type="button" class="lnk" onclick={onclear}>{term ? t('plugins.ghost.clearSearch') : t('plugins.ghost.clearFilters')}</button>
</p>

<style>
	.ghost { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; margin: 6px 0 0; padding: 12px 14px; border: 1px dashed var(--line-strong); border-radius: 8px; color: var(--text-muted); font-size: 14px; }
	.lnk { padding: 0; border: 0; background: none; color: var(--text); font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
	.lnk:hover { color: var(--accent); }
</style>
