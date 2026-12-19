<script lang="ts">
	import type { Snippet } from 'svelte';
	// One row of a title's Settings: a label, a short tip, and the control on the right (or under it when the control is wide). With onclick the whole row is a button.
	let {
		label,
		tip,
		tipWrap = false,
		tipTestid,
		stack = false,
		danger = false,
		onclick,
		disabled = false,
		title,
		testid,
		dir,
		detail,
		children
	}: {
		label: string;
		tip?: string;
		/** The tip may run over several lines; otherwise it is cut to one. */
		tipWrap?: boolean;
		tipTestid?: string;
		/** The control goes on its own line under the label (segmented choices). */
		stack?: boolean;
		danger?: boolean;
		onclick?: () => void;
		disabled?: boolean;
		title?: string;
		testid?: string;
		dir?: 'auto' | 'ltr' | 'rtl';
		/** Under the tip: a small preview. */
		detail?: Snippet;
		children?: Snippet;
	} = $props();
</script>

{#snippet text()}<span class="text"><b>{label}</b>{#if tip}<small class:wrap={tipWrap} data-testid={tipTestid} {dir}>{tip}</small>{/if}{@render detail?.()}</span>{/snippet}

{#if onclick}
	<button type="button" class="setting-row action" class:danger {disabled} {title} data-testid={testid} {onclick}>{@render text()}{@render children?.()}</button>
{:else}
	<div class="setting-row" class:stack class:danger {title} data-testid={testid}>{@render text()}{@render children?.()}</div>
{/if}

<style>
	.setting-row { display: flex; align-items: center; justify-content: space-between; gap: 16px; width: 100%; padding: 14px 20px; border: 0; background: none; color: var(--text); text-align: start; text-decoration: none; font: inherit; }
	.setting-row:not(:first-child) { box-shadow: inset 0 .5px 0 color-mix(in srgb, var(--text) 10%, transparent); }
	.action { cursor: pointer; }
	.action:hover:not(:disabled) { background: color-mix(in srgb, var(--text) 4%, transparent); }
	.action:disabled { cursor: progress; opacity: .7; }
	.action:focus-visible { outline: none; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.stack { display: grid; gap: 10px; justify-content: stretch; }
	.text { display: grid; gap: 3px; min-width: 0; }
	b { font: 600 15px/1.2 var(--font-ui); }
	small { color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	small.wrap { white-space: normal; overflow-wrap: anywhere; }
	.setting-row :global(svg) { flex: none; color: var(--text-muted); }
	.danger b, .danger :global(svg) { color: var(--fail-text); }
</style>
