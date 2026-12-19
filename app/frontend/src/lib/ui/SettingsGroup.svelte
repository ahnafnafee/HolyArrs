<script lang="ts">
	import type { Snippet } from 'svelte';
	// One group of a title's Settings tab (Downloads, Naming & folders, Metadata, Danger): a section heading (same style as Library's) over a card of SettingRows.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	let { title = '', danger = false, testid, children }: { title?: string; danger?: boolean; testid?: string; children: Snippet } = $props();
</script>

<section class="group" class:danger data-testid={testid}>
	{#if title || danger}<h3 class="group-title">{title || t('ui.settingsGroups.danger')}</h3>{/if}
	<div class="card">{@render children()}</div>
</section>

<style>
	.group { display: grid; gap: 12px; min-width: 0; }
	.group-title { margin: 0; font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; }
	.card { display: grid; padding: 0; grid-template-columns: minmax(0, 1fr); border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); overflow: hidden; }
</style>
