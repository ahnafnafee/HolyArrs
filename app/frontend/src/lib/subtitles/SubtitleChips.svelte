<script lang="ts">
	// A copy's subtitle languages, set inside a wrapping row of chips. A language with a note (inside the video or a file beside it, its site,
	// forced or hearing-impaired) is a button: hovering shows the note, and a tap or Enter shows it on its own line below, so phones and keyboards get it too.
	let { chips }: { chips: { code: string; tip: string }[] } = $props();
	let shown = $state('');
	const note = $derived(chips.find((c) => c.code === shown)?.tip ?? '');
</script>

{#each chips as c (c.code)}{#if c.tip}<button type="button" class="chip" title={c.tip} aria-expanded={shown === c.code} onclick={() => (shown = shown === c.code ? '' : c.code)}>{c.code}</button>{:else}<span class="chip">{c.code}</span>{/if}{/each}{#if note}<span class="note" role="status">{note}</span>{/if}

<style>
	.chip { display: inline-flex; align-items: center; height: 20px; padding: 0 7px; border-radius: 99px; border: 1px solid color-mix(in srgb, var(--text) 30%, transparent); background: none; color: var(--text-muted); font: 700 11px/1 var(--font-ui); letter-spacing: .03em; }
	/* The button keeps the chip's size; its tap area reaches 26px. */
	button.chip { position: relative; cursor: pointer; }
	button.chip::before { content: ''; position: absolute; inset: -3px; }
	button.chip[aria-expanded='true'] { color: var(--text); border-color: color-mix(in srgb, var(--text) 60%, transparent); }
	button.chip:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.note { flex-basis: 100%; white-space: pre-line; color: var(--text-muted); font: 500 12px/1.4 var(--font-ui); }
</style>
