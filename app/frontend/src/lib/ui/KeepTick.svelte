<script lang="ts">
	import Icon from './Icon.svelte';
	// The keep-up-to-date tick box of a season, an episode or an album: off, on, or partly on.
	let { look, label, title, small = false, disabled = false, onclick, testid }: { look: 'on' | 'off' | 'part'; label: string; title?: string; small?: boolean; disabled?: boolean; onclick: (e: MouseEvent) => void; testid?: string } = $props();
</script>

<button type="button" class="keep" class:on={look === 'on'} class:part={look === 'part'} class:small aria-pressed={look === 'on' ? 'true' : look === 'part' ? 'mixed' : 'false'} aria-label={label} {title} {disabled} data-testid={testid} {onclick}>
	<Icon name={look === 'part' ? 'dash' : 'check'} size={small ? 12 : 14} />
</button>

<style>
	.keep { position: relative; flex: none; display: grid; place-items: center; width: 24px; height: 24px; padding: 0; border: 1.5px solid color-mix(in srgb, var(--text) 50%, transparent); border-radius: var(--r-sm); background: none; color: transparent; cursor: pointer; }
	.keep.small { border-radius: calc(5px * var(--radius-scale, 1)); }
	.keep.on { border-color: var(--ok); background: var(--ok); color: #fff; }
	.keep.part { border-color: var(--ok); color: var(--ok-text, var(--ok)); }
	.keep:disabled { opacity: .35; cursor: default; }
	.keep:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	/* The box is small; its hit area reaches 44px. */
	@media (pointer: coarse) { .keep::after { content: ''; position: absolute; inset: -10px; } }
</style>
