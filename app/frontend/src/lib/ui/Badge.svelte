<script lang="ts">
	// A tiny label chip, drawn as an art pill when placed over artwork.
	import ArtPill from './ArtPill.svelte';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	let { label, on = 'surface', title }: { label: string; on?: 'surface' | 'art'; title?: string } = $props();
</script>

{#if on === 'art'}<ArtPill text={serverWords(label)} label={title} />{:else}<span class="ui-badge {on}" {title}>{serverWords(label)}</span>{/if}

<style>
	.ui-badge { display: inline-flex; align-items: center; border: 1px solid var(--line-strong); color: var(--text-muted); white-space: nowrap;  height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); font-variant-numeric: tabular-nums; }
</style>
