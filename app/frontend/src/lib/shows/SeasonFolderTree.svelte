<script lang="ts">
	// A small folder tree showing where a show's episodes go with its season folder choice.
	import Icon from '#lib/ui/Icon.svelte';

	let { show, season, on }: { show: string; season: string; on: boolean } = $props();
</script>

<ul class="folder-tree" data-testid="season-folder-tree">
	<li><Icon name="folder" size={14} /><span>{show}</span>
		<ul>
			{#if on}
				<li><Icon name="folder" size={14} /><span>{season || 'Season 01'}</span><ul><li><span>S01E01.mkv</span></li></ul></li>
			{:else}
				<li><span>S01E01.mkv</span></li>
			{/if}
		</ul>
	</li>
</ul>

<style>
	.folder-tree, .folder-tree ul { list-style: none; margin: 0; padding: 0; }
	.folder-tree { margin-top: var(--s-2); padding: var(--s-2) var(--s-3); border-radius: var(--r-sm); background: var(--surface-2); color: var(--text-muted); font-size: 13px; min-width: 0; }
	.folder-tree ul { padding-inline-start: 18px; }
	.folder-tree li { min-width: 0; overflow-wrap: anywhere; }
	.folder-tree :global(svg) { vertical-align: -2px; margin-inline-end: 6px; }
</style>
