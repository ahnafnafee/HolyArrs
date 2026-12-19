<script lang="ts">
	// The one menu picker of a Settings row: the chosen word and a chevron; the choices open in a menu.
	import Icon from './Icon.svelte';
	import Menu, { type MenuItem } from './Menu.svelte';
	let { label, text, items, width = 220 }: { label: string; text: string; items: MenuItem[]; width?: number } = $props();
</script>

<div class="pick"><Menu {label} variant="button" {items} {width}>{#snippet trigger()}<span>{text}</span><Icon name="chevronDown" size={14} />{/snippet}</Menu></div>

<style>
	.pick { flex: none; max-width: 55%; min-width: 0; }
	.pick :global(.ui-pop) { display: flex; max-width: 100%; }
	.pick :global(.trigger) { max-width: 100%; min-width: 0; overflow: hidden; height: 34px; padding: 0 10px; border-radius: calc(9px * var(--radius-scale, 1)); color: var(--text-muted); font: 500 14px/1 var(--font-ui); }
	.pick :global(.trigger span) { display: block; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.pick :global(.trigger svg) { flex: none; }
	.pick :global(.trigger:hover), .pick :global(.trigger[aria-expanded='true']) { background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text); }
	@media (pointer: coarse) { .pick :global(.trigger) { height: 44px; } }
</style>
