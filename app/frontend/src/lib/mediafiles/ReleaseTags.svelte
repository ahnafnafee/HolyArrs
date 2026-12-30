<script lang="ts">
	// Quality badges from what the server read from a Release name, so every list shows the judge's reading.
	import type { ReleaseView } from '#lib/core/types.ts';
	import { readTags } from './releases.ts';

	let { release }: { release: Pick<ReleaseView, 'read'> } = $props();
	const tags = $derived(readTags(release));
</script>

{#each tags as tag (tag)}<span class="rtag" data-testid="release-tag">{tag}</span>{/each}

<style>
	.rtag { display: inline-flex; align-items: center; border: 1px solid color-mix(in srgb, var(--text) 28%, transparent); color: var(--text-muted); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
</style>
