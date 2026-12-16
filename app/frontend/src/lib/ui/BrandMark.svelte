<script lang="ts">
	// The HolyArrs mark drawn inline, so each part takes the theme's logo colours (--logo-* in tokens.css).
	// The theme's logo decoration (effects.logo) shows from the <html data-logo> flag; `logo` overrides it (the theme editor's preview).
	let { size = 28, edge = true, logo, at }: { size?: number; edge?: boolean; logo?: string; /** Where this mark sits, for a person's own decoration (--logo-deco-*). 'always' shows it whenever one is set. */ at?: 'sidebar' | 'loading' | 'always' } = $props();
	const id = $props.id();
</script>

<span class="bm" class:hat-on={logo === 'santa-hat'} class:hat-off={logo !== undefined && logo !== 'santa-hat'} style:width="{size}px" style:height="{size}px"
><svg class="brand-mark" width={size} height={size} viewBox="0 0 100 100" aria-hidden="true"
	><defs><clipPath id="bm{id}"><rect x="17.5" y="17.5" width="65" height="65" rx="4" transform="rotate(45 50 50)" /></clipPath></defs
	>{#if edge}<rect x="17.5" y="17.5" width="65" height="65" rx="4" transform="rotate(45 50 50)" fill="none" stroke="var(--logo-edge)" stroke-width="2.2" />{/if}<g clip-path="url(#bm{id})"
		><rect width="100" height="100" fill="var(--logo-base)" /><path d="M50 0C42 18 46 32 58 41C70 50 66 70 54 100L110 100L110 0Z" fill="var(--logo-red)" /><path
			d="M50 0C42 18 46 32 58 41C70 50 66 70 54 100L110 100L110 0Z"
			fill="var(--logo-grey)"
			transform="rotate(180 50 50)"
		/></g
	><path d="M50 26.8Q54.5 44.3 72 48.8Q54.5 53.3 50 70.8Q45.5 53.3 28 48.8Q45.5 44.3 50 26.8Z" fill="var(--logo-star)" /></svg
><i class="hat" aria-hidden="true"></i>{#if at}<i class="deco at-{at}" aria-hidden="true"></i>{/if}</span
>

<style>
	.bm { position: relative; display: block; flex: none; line-height: 0; }
	.brand-mark { display: block; flex: none; }
	/* The theme's Santa hat (--logo-hat, theme-apply.ts): a 432x320 overlay drawn for a 275px mark placed at (61,45). */
	.hat { display: none; position: absolute; left: -22.18%; top: -16.36%; width: 157.09%; height: 116.36%; pointer-events: none; z-index: 2; background: var(--logo-hat, none) 0 0 / 100% 100% no-repeat; }
	:global(html[data-logo='santa-hat']) .bm:not(.hat-off) .hat, .bm.hat-on .hat { display: block; }
	/* Reduce motion, in the app or on the device, gets the still hat. */
	:global(html[data-motion='reduce']) .hat { background-image: var(--logo-hat-still, none); }
	@media (prefers-reduced-motion: reduce) { .hat { background-image: var(--logo-hat-still, none); } }
	/* A person's own decoration, drawn as a background picture (never inline SVG). */
	.deco { position: absolute; z-index: 3; left: var(--logo-deco-x, 0); top: var(--logo-deco-y, 0); width: var(--logo-deco-size, 100%); aspect-ratio: 1; background: var(--logo-deco, none) center / contain no-repeat; rotate: var(--logo-deco-rot, 0deg); pointer-events: none; display: none; }
	.deco.at-sidebar { display: var(--logo-deco-sidebar, none); }
	.deco.at-loading { display: var(--logo-deco-loading, none); }
	.deco.at-always { display: block; }
</style>
