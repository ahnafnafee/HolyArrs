<script lang="ts" generics="V extends string | number">
	import type { Snippet } from 'svelte';
	import { tick } from 'svelte';
	// A short radio group as pills (Quality, Subtitles, Release kinds, Versions), with an optional trailing menu for a custom choice.
	let {
		options,
		value,
		label,
		onpick,
		disabled = false,
		arrows = false,
		fit = false,
		more,
		moreOn = false,
		testid
	}: {
		options: { value: V; label: string; title?: string }[];
		value: V | null | undefined;
		label: string;
		onpick: (v: V) => void;
		disabled?: boolean;
		/** Arrow keys move the pick, as in any radio group; otherwise Tab goes through the pills. */
		arrows?: boolean;
		fit?: boolean;
		/** The Custom menu, last in the bar. */
		more?: Snippet;
		moreOn?: boolean;
		testid?: string;
	} = $props();

	function key(ev: KeyboardEvent) {
		if (!arrows) return;
		const step = ({ ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 } as Record<string, number>)[ev.key];
		if (!step) return;
		ev.preventDefault();
		const el = ev.currentTarget as HTMLElement;
		// Left and right swap in a right-to-left language.
		const dir = (ev.key === 'ArrowLeft' || ev.key === 'ArrowRight') && getComputedStyle(el).direction === 'rtl' ? -step : step;
		const at = options.findIndex((o) => o.value === value);
		onpick(options[(at + dir + options.length) % options.length].value);
		void tick().then(() => el.querySelector<HTMLElement>('[aria-checked="true"]')?.focus());
	}
</script>

<!-- svelte-ignore a11y_interactive_supports_focus -->
<div class="seg" class:fit role="radiogroup" aria-label={label} data-testid={testid} onkeydown={key}>
	{#each options as o (o.value)}
		<button type="button" role="radio" aria-checked={o.value === value} tabindex={arrows && o.value !== value ? -1 : 0} class:on={o.value === value} title={o.title} {disabled} onclick={() => onpick(o.value)}>{o.label}</button>
	{/each}
	{#if more}<div class="more" class:on={moreOn}>{@render more()}</div>{/if}
</div>

<style>
	.seg { display: flex; flex-wrap: wrap; gap: 2px; padding: 3px; border-radius: var(--r-btn); background: color-mix(in srgb, var(--text) 7%, transparent); min-width: 0; }
	.fit { width: fit-content; max-width: 100%; }
	button, .more :global(.trigger) { flex: 1 1 auto; min-width: 0; display: inline-flex; align-items: center; justify-content: center; gap: 3px; height: 32px; padding: 0 8px; border: 0; border-radius: calc(8px * var(--radius-scale, 1)); background: none; color: color-mix(in srgb, var(--text) 82%, transparent); font: 600 13px/1 var(--font-ui); cursor: pointer; transition: background var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out); }
	button { flex: 1 0 auto; }
	.fit button { min-width: 72px; padding: 0 14px; }
	button:hover:not(.on):not(:disabled), .more:not(.on) :global(.trigger:hover) { color: var(--text); }
	button.on, .more.on :global(.trigger) { background: var(--surface-1, var(--bg)); color: var(--text); box-shadow: 0 0 0 1px color-mix(in srgb, var(--text) 10%, transparent), 0 1px 2px color-mix(in srgb, var(--shade, #000) 20%, transparent); }
	button:disabled { cursor: default; }
	button:focus-visible, .more :global(.trigger:focus-visible) { box-shadow: var(--focus-ring); }
	.more { flex: 1 1 auto; min-width: 0; max-width: 100%; display: flex; }
	/* The shared menu button has a taller minimum; match the other segments so Custom sits on the same line. */
	.more :global(.ui-pop) { display: flex; flex: 1 1 auto; min-width: 0; align-self: stretch; }
	.more :global(.trigger) { width: 100%; min-height: 0; line-height: 1; }
	.more :global(i) { font-style: normal; overflow: hidden; text-overflow: ellipsis; }
	@media (pointer: coarse) { button, .more :global(.trigger) { height: 44px; } }
	@media (max-width: 420px) { button, .more :global(.trigger) { padding: 0 6px; font-size: 12.5px; } }
</style>
