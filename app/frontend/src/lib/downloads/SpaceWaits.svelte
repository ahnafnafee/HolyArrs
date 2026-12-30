<script lang="ts">
	import { spaceLine, type SpaceWait } from './space-wait.ts';
	let { waits }: { waits: SpaceWait[] } = $props();
</script>

<ul class="notes" aria-live="polite" data-testid="space-waits">
	{#each waits as wait (wait)}
		<li><b>{wait.name}</b> · {spaceLine(wait)}</li>
	{/each}
</ul>

<style>
	.notes { list-style: none; margin: 0; padding: var(--s-2) var(--gutter) 0; display: grid; gap: 2px; color: var(--text-muted); font: var(--t-footnote); }
	/* On desktop the notes live in the status popover (DlSections), behind a dot; the bare list is for narrower screens, which have no such popover. */
	@media (min-width: 768px) { .notes { display: none; } }
</style>
