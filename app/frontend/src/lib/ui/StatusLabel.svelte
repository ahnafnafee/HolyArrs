<script lang="ts">
	import type { Snippet } from 'svelte';
	// A row's state as a pill: the shared dot and its words (Have, Downloading, Failed, Missing, Not out yet).
	import StatusDot from './StatusDot.svelte';
	let { tone, children }: { tone: string; children: Snippet } = $props();
</script>

<span class="label {tone}" data-tone={tone} data-testid="status-label"><StatusDot {tone} />{@render children()}</span>

<style>
	.label { display: inline-flex; align-items: center; gap: 7px; height: 26px; padding: 0 10px; border-radius: calc(99px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text); font: 600 12px/1 var(--font-ui); white-space: nowrap; }
	.have { color: var(--ok-text); background: color-mix(in srgb, var(--ok) 12%, transparent); }
	.downloading { color: var(--info-text); background: color-mix(in srgb, var(--info) 12%, transparent); }
	.failed { color: var(--fail-text); background: color-mix(in srgb, var(--fail) 12%, transparent); }
	/* Not out yet: no fill, just a ring. */
	.future { color: var(--text-muted); background: none; box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--text) 14%, transparent); }
</style>
