<!-- The large add-on card (Plugins and Themes "Large" view): a big media area on top, then name and tags, words, author, and a footer with chips and the main action. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let {
		label,
		onopen,
		picked = false,
		testid,
		id,
		footid,
		tint,
		media,
		name,
		about,
		by,
		chips,
		actions,
		extra
	}: {
		label: string;
		onopen: () => void;
		picked?: boolean;
		testid?: string;
		id?: string;
		footid?: string;
		tint?: (node: HTMLElement) => void;
		media: Snippet;
		name: Snippet;
		about: Snippet;
		by: Snippet;
		chips?: Snippet;
		actions?: Snippet;
		extra?: Snippet;
	} = $props();

	const paint = (node: HTMLElement) => tint?.(node);
</script>

<li class="tile card big s3 s4" class:picked use:paint data-testid={testid} data-id={id}>
	<button type="button" class="open" aria-label={label} onclick={onopen}></button>
	<div class="media">{@render media()}</div>
	<h2 class="pname" dir="auto">{@render name()}</h2>
	<p class="full small" dir="auto">{@render about()}</p>
	<span class="by xs">{@render by()}</span>
	<div class="bfoot" data-testid={footid}>{@render chips?.()}<span class="st">{@render actions?.()}</span></div>
	{@render extra?.()}
</li>

<style>
	@property --card-fill { syntax: '<color>'; inherits: false; initial-value: transparent; }
	@property --card-wash { syntax: '<percentage>'; inherits: false; initial-value: 12%; }
	.tile { position: relative; min-width: 0; margin: 0; align-self: stretch; transition: box-shadow 200ms ease, background-color 200ms ease, --card-fill 200ms ease, --card-wash 200ms ease; }
	.open { position: absolute; inset: 0; z-index: 0; border: 0; padding: 0; background: none; border-radius: inherit; cursor: pointer; outline: none; }
	.card { display: flex; flex-direction: column; gap: 6px; overflow: hidden; padding: 10px 16px 16px; }
	.card > :not(.open) { position: relative; pointer-events: none; min-width: 0; }
	.media { aspect-ratio: 16 / 9; margin: 0 -6px 6px; border-radius: calc(16px * var(--radius-scale, 1)); overflow: hidden; display: grid; place-items: center; background: linear-gradient(135deg, color-mix(in srgb, var(--tint, var(--accent)) 42%, var(--surface-1)), color-mix(in srgb, var(--tint, var(--accent)) 14%, var(--surface-1))); box-shadow: 0 0 0 1px var(--line); }
	.media > :global(*) { grid-area: 1 / 1; }
	/* An icon (no picture) fills about 45% of the media height. */
	.media > :global(.pic) { width: 25%; height: auto; aspect-ratio: 1; border-radius: 22%; }
	.pname { margin: 0; font: var(--t-headline); font-size: 18px; font-weight: 600; letter-spacing: normal; line-height: 24px; height: 24px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.full { margin: 0; font-size: 14px; font-weight: 400; color: var(--text-muted); display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; line-height: 20px; height: 40px; overflow-wrap: anywhere; }
	.by { font-size: 12px; line-height: 18px; display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); overflow: hidden; white-space: nowrap; height: 18px; }
	.bfoot { display: flex; flex-wrap: nowrap; align-items: center; gap: var(--s-2); min-width: 0; margin-top: 6px; }
	/* Touch screens get 44px buttons; the footer keeps that height on every card so all cards match. */
	@media (max-width: 767px), (pointer: coarse) { .bfoot { min-height: 44px; } }
	.st { flex: none; max-width: 60%; margin-inline-start: auto; pointer-events: auto; z-index: 1; display: inline-flex; align-items: center; gap: 8px; }
	.st:has(:global(.open-pg)) { gap: 6px; }
	.bfoot .st:has(:global(.need)) { flex: 0 100 auto; min-width: 30%; }
	.card > :global(.udot) { position: absolute; top: 18px; right: 22px; width: 9px; height: 9px; border-radius: 50%; background: var(--accent); box-shadow: 0 0 0 2px var(--surface-1); pointer-events: none; }
	.s3 { border-radius: var(--r-modal); box-shadow: inset 0 0 0 5px var(--surface-2), inset 0 0 0 6px var(--line), inset 0 7px 0 -1px rgb(255 255 255 / 0.05), 0 0 0 1px var(--line), 0 14px 32px -20px color-mix(in srgb, var(--shade, #000) 45%, transparent); }
	.s4 { --card-fill: var(--surface-1); --card-wash: 12%; background: linear-gradient(180deg, color-mix(in srgb, var(--tint, var(--card-fill)) var(--card-wash), var(--card-fill)) 0%, var(--card-fill) 45%); }
	.s3 :global(.pic) { box-shadow: 0 0 0 1px color-mix(in srgb, var(--shade, #000) 8%, transparent), 0 4px 10px -4px color-mix(in srgb, var(--shade, #000) 35%, transparent); }
	.s3 :global(.get) { color: var(--text); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line-strong), 0 1px 2px color-mix(in srgb, var(--shade, #000) 12%, transparent); transition: background-color 150ms ease, scale 150ms ease; }
	.s3 :global(.get:active) { scale: 0.96; }
	.picked { box-shadow: 0 0 0 2px var(--line-strong); }
	/* Hover fills the card with surface-2 by moving the gradient's own colours (registered at the top, so they fade). Swapping the whole
	   background dropped the gradient at once and faded the colour in from transparent: for a moment the card showed what is
	   behind it (a theme's backdrop, orbs or snow), which read as the hover flickering on and off. */
	.card.s4:is(:hover, :has(.open:focus-visible)) { --card-fill: var(--surface-2); --card-wash: 0%; }
	.card:is(:hover, :has(.open:focus-visible)) { z-index: 2; }
	.card:has(.open:focus-visible) { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 3px; }
	/* Shared pills (Themes is the reference): New/Trending after the name, version and downloads in the footer. */
	.pname :global(.tag) { display: inline-flex; align-items: center; height: 18px; margin-left: 6px; padding: 0 7px; border-radius: var(--r-pill); font-size: 11px; font-weight: 600; line-height: 1; vertical-align: 2px; white-space: nowrap; color: var(--text); }
	.pname :global(.tag.new) { background: color-mix(in srgb, var(--accent) 16%, var(--surface-2)); }
	.pname :global(.tag.hot) { background: color-mix(in srgb, var(--wait) 18%, var(--surface-2)); }
	.bfoot :global(.chips .chip) { font-size: 11px; font-weight: 500; height: 20px; line-height: 20px; }
	.st :global(.get) { font-size: 13px; font-weight: 600; }
</style>
