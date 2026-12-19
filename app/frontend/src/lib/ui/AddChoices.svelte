<!-- The option rows of an Add window (Plugins +, Themes +): icon, one-line title, one-line description, chevron.
     A row that opens a panel below passes expanded; a row that moves on to another step leaves it undefined. -->
<script lang="ts">
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';

	export type AddChoice = { id: string; icon: IconName; title: string; body: string; expanded?: boolean; testid?: string };
	let { label, items, onpick }: { label: string; items: AddChoice[]; onpick: (id: string) => void } = $props();
</script>

<div class="rows" role="group" aria-label={label}>
	{#each items as c (c.id)}
		<button type="button" class="row" aria-expanded={c.expanded} onclick={() => onpick(c.id)} data-testid={c.testid}>
			<span class="ic" aria-hidden="true"><Icon name={c.icon} size={18} /></span>
			<span class="tx"><b title={c.title}>{c.title}</b><span title={c.body}>{c.body}</span></span>
			<span class="go" class:open={c.expanded} aria-hidden="true"><Icon name="chevronRight" size={16} /></span>
		</button>
	{/each}
</div>

<style>
	.rows { display: grid; gap: 6px; min-width: 0; }
	.row { display: flex; align-items: center; gap: 12px; width: 100%; min-width: 0; min-height: 60px; padding: 10px 12px; border: 0; border-radius: var(--r-card); background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); color: var(--text); font: inherit; text-align: start; cursor: pointer; transition: background-color 150ms ease, box-shadow 150ms ease, transform 120ms ease; }
	.row:hover { background: var(--surface-3, var(--line)); }
	.row:active { transform: scale(0.99); }
	.row[aria-expanded='true'] { box-shadow: 0 0 0 1px var(--line-strong); background: var(--surface-3, var(--line)); }
	.row:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.ic { flex: none; display: grid; place-items: center; width: 36px; height: 36px; border-radius: calc(9px * var(--radius-scale, 1)); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); color: var(--text); }
	.tx { flex: 1; display: grid; gap: 2px; min-width: 0; }
	.tx b, .tx span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.tx b { font-size: 14px; font-weight: 600; }
	.tx span { font-size: 12.5px; color: var(--text-muted); }
	.go { flex: none; display: grid; color: var(--text-muted); transition: transform 150ms ease; }
	.go.open { transform: rotate(90deg); }
	:global([dir='rtl']) .go:not(.open) { transform: scaleX(-1); }
	@media (pointer: coarse) { .row { min-height: 64px; } }
	@media (max-width: 520px) { .tx span { white-space: normal; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; } }
	@media (prefers-reduced-motion: reduce) { .row, .go { transition: none; } .row:active { transform: none; } }
</style>
