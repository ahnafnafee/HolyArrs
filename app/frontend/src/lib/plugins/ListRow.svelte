<!-- One add-on per row (Plugins and Themes "List" view): icon, name, group, author, version, downloads, then the main action. Narrow lists drop to icon, name, words and action. -->
<script lang="ts">
	import './abox.css';
	import type { Snippet } from 'svelte';

	let {
		label,
		onopen,
		picked = false,
		testid,
		id,
		tint,
		icon,
		name,
		about,
		cat,
		by,
		ver,
		dl,
		actions,
		extra
	}: {
		label: string;
		onopen: () => void;
		picked?: boolean;
		testid?: string;
		id?: string;
		tint?: (node: HTMLElement) => void;
		icon: Snippet;
		name: Snippet;
		about: Snippet;
		cat?: Snippet;
		by: Snippet;
		ver?: Snippet;
		dl?: Snippet;
		actions?: Snippet;
		extra?: Snippet;
	} = $props();

	const paint = (node: HTMLElement) => tint?.(node);
</script>

<li class="lrow v1" class:picked use:paint data-testid={testid} data-id={id}>
	<button type="button" class="open" aria-label={label} onclick={onopen}></button>
	<span class="lg">{@render icon()}</span>
	<h2 class="pname" dir="auto">{@render name()}</h2>
	<p class="one small" dir="auto">{@render about()}</p>
	<span class="cat">{@render cat?.()}</span>
	<span class="by xs">{@render by()}</span>
	<span class="ver xs">{@render ver?.()}</span>
	<span class="dl xs">{@render dl?.()}</span>
	<span class="st">{@render actions?.()}</span>
	{@render extra?.()}
</li>

<style>
	.lrow { position: relative; display: grid; align-items: center; gap: 2px var(--s-3); min-width: 0; padding: 8px 14px; border-radius: var(--r-card); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); grid-template-columns: 32px minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1fr) 64px 84px 136px; grid-template-areas: 'lg nm ct by vr dl st'; transition: box-shadow 200ms ease, background-color 200ms ease; }
	.open { position: absolute; inset: 0; z-index: 0; border: 0; padding: 0; background: none; border-radius: inherit; cursor: pointer; outline: none; }
	.lrow > :not(.open) { position: relative; pointer-events: none; min-width: 0; }
	/* The actions sit above the whole-row open button and take their own clicks. */
	.lrow > .st { pointer-events: auto; z-index: 1; }
	.lg { grid-area: lg; display: inline-flex; }
	.pname { grid-area: nm; justify-self: start; max-width: 100%; margin: 0; font: var(--t-headline); font-size: 15px; font-weight: 600; letter-spacing: normal; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.one { grid-area: ds; margin: 0; font-size: 14px; font-weight: 400; line-height: 21px; color: var(--text-muted); display: none; -webkit-box-orient: vertical; -webkit-line-clamp: 1; line-clamp: 1; overflow: hidden; }
	.cat { grid-area: ct; justify-self: center; display: inline-flex; align-items: center; color: var(--text-muted); font-size: 12px; font-weight: 400; line-height: 18px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.cat:empty { visibility: hidden; }
	.by { grid-area: by; justify-self: center; max-width: 100%; font-size: 12px; line-height: 18px; display: inline-flex; align-items: center; gap: 6px; margin: 0; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ver { grid-area: vr; justify-self: center; font-size: 12px; font-weight: 400; line-height: 18px; display: inline-flex; color: var(--text-muted); font-variant-numeric: tabular-nums; }
	.dl { grid-area: dl; justify-self: center; text-align: center; font-size: 12px; line-height: 18px; color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.ver :global(.dls) { color: var(--text-muted); white-space: nowrap; }
	.ver :global(.dls)::before { content: '·'; margin: 0 5px; }
	.st { grid-area: st; pointer-events: auto; z-index: 1; justify-self: end; display: inline-flex; align-items: center; gap: 8px; }
	.st :global(.get) { font-size: 13px; font-weight: 600; color: var(--text); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line-strong), 0 1px 2px color-mix(in srgb, var(--shade, #000) 12%, transparent); white-space: nowrap; }
	.lrow > :global(.nolock) { grid-column: 1 / -1; }
	.picked { box-shadow: 0 0 0 2px var(--line-strong); }
	.lrow:is(:hover, :has(.open:focus-visible)) { z-index: 2; background: var(--surface-2); }
	.lrow:has(.open:focus-visible) { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 3px; }
	@container (max-width: 560px) {
		.lrow { grid-template-columns: auto minmax(0, 1fr) auto; grid-template-areas: 'lg nm st' 'lg ds st'; }
		.one { display: -webkit-box; }
		.cat, .by, .ver, .dl { display: none; }
	}
	/* Shared pills (Themes is the reference): New/Trending after the name, version and downloads in the footer. */
	.pname :global(.tag) { display: inline-flex; align-items: center; height: 18px; margin-left: 6px; padding: 0 7px; border-radius: var(--r-pill); font-size: 11px; font-weight: 600; line-height: 1; vertical-align: 2px; white-space: nowrap; color: var(--text); }
	.pname :global(.tag.new) { background: color-mix(in srgb, var(--accent) 16%, var(--surface-2)); }
	.pname :global(.tag.hot) { background: color-mix(in srgb, var(--wait) 18%, var(--surface-2)); }
</style>
