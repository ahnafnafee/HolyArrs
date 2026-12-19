<script lang="ts" generics="T extends string">
	import type { Snippet } from 'svelte';
	// A small pill group that filters a list (All / Failed / Imported, Included / Not included / All), with an optional trailing control such as Expand all.
	let {
		options,
		value,
		label,
		onchange,
		end
	}: {
		options: { value: T; label: string; testid?: string }[];
		value: T;
		label: string;
		onchange: (v: T) => void;
		/** Beside the pills: Expand all and the like. */
		end?: Snippet;
	} = $props();
</script>

<div class="chips" data-testid="filter-chips">
	{#if options.length > 1}
		<span class="group" role="group" aria-label={label}>
			{#each options as o (o.value)}
				<button type="button" class:on={value === o.value} aria-pressed={value === o.value} data-testid={o.testid} onclick={() => onchange(o.value)}>{o.label}</button>
			{/each}
		</span>
	{/if}
	{@render end?.()}
</div>

<style>
	.chips { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; min-width: 0; }
	.group { display: inline-flex; flex-wrap: wrap; gap: 6px; }
	.group button { display: inline-flex; align-items: center; gap: 8px; height: 32px; padding: 0 14px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 8%, transparent); color: var(--text); font: 600 13px/1 var(--font-ui); white-space: nowrap; cursor: pointer; }
	.group button:hover { filter: brightness(1.08); }
	.group button.on { background: var(--text); color: var(--bg); }
	.group button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .group button { height: 44px; } }
	@media (max-width: 600px) { .group button { padding: 0 10px; } }
</style>
