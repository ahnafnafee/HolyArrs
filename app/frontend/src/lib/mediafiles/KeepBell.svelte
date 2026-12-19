<script lang="ts">
	// The kept bell, the same in every Library view: whether a title is kept up to date, apart from its status.
	// on: a solid bell with the tick cut out of it (one shape with a tick-shaped hole, so the colour behind shows
	// through; no SVG mask: masks in every row upset repainting in Chromium browsers and left menu ghosts); part: the outlined bell
	// with a tick, for a show that still keeps a season or an episode; off: the plain grey bell. Its words say the
	// same, with the quality the title was added at (keepWords in library-state.ts). bare draws just the bell, for a
	// button that brings its own box and words (a poster's keep button). href makes it a link (a show's bell opens its
	// Library settings, where its seasons and episodes are ticked).
	import Icon from '#lib/ui/Icon.svelte';
	import type { KeepLook } from './library-state.ts';

	let { look, label = '', size = 16, bare = false, href }: { look: KeepLook; label?: string; size?: number; bare?: boolean; href?: string } = $props();

</script>

{#snippet bell()}
	{#if look === 'on'}
		<svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true" class="solid">
			<path d="M6.00 10.75 6.00 14.30 5.88 14.88 5.75 15.21 5.56 15.51 4.61 16.52 4.44 16.84 4.37 17.17 4.40 17.63 4.47 17.87 4.59 18.10 4.90 18.45 5.27 18.66 5.49 18.72 5.75 18.75 18.36 18.75 18.73 18.66 19.04 18.49 19.33 18.21 19.53 17.87 19.62 17.57 19.64 17.31 19.60 16.98 19.51 16.71 19.30 16.40 18.58 15.67 18.40 15.45 18.19 15.08 18.06 14.67 18.00 14.23 18.00 10.75 17.95 10.02 17.78 9.15 17.52 8.41 17.22 7.79 16.79 7.14 16.21 6.47 15.69 6.02 15.04 5.58 14.25 5.19 13.51 4.94 12.73 4.80 11.95 4.75 11.17 4.81 10.40 4.97 9.66 5.23 9.04 5.53 8.39 5.96 7.79 6.47 7.27 7.06 6.83 7.71 6.48 8.41 6.22 9.15 6.05 10.02ZM10.47 14.73 8.49 12.71 8.38 12.52 8.32 12.31 8.30 12.10 8.32 11.89 8.38 11.68 8.49 11.49 8.62 11.32 8.79 11.19 8.98 11.08 9.19 11.02 9.40 11.00 9.61 11.02 9.82 11.08 10.01 11.19 11.23 12.38 13.81 9.69 13.97 9.55 14.16 9.44 14.36 9.38 14.58 9.35 14.79 9.37 15.00 9.42 15.19 9.52 15.36 9.66 15.50 9.82 15.61 10.01 15.67 10.21 15.70 10.43 15.68 10.64 15.63 10.85 15.53 11.04 15.39 11.21 12.04 14.71 11.88 14.85 11.69 14.96 11.48 15.03 11.26 15.05 11.04 15.03 10.83 14.97 10.64 14.87Z" fill="currentColor" fill-rule="evenodd" />
			<path d="M12 3.5v1.25M9.9 20.1a2.25 2.25 0 0 0 4.2 0" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" />
		</svg>
	{:else}
		<Icon name={look === 'part' ? 'bellOn' : 'bell'} {size} />
	{/if}
{/snippet}

{#if bare}
	{@render bell()}
{:else if href}
	<a class="keep {look} link" {href} aria-label={label} title={label} data-testid="keep-bell" data-keep={look}>{@render bell()}</a>
{:else}
	<span class="keep {look}" role="img" aria-label={label} title={label} data-testid="keep-bell" data-keep={look}>{@render bell()}</span>
{/if}

<style>
	.keep { display: grid; place-items: center; flex: none; width: 26px; height: 26px; border-radius: 50%; color: var(--text-muted); }
	.keep.on, .keep.part { color: var(--ok, #2fa36b); background: color-mix(in srgb, var(--ok, #2fa36b) 14%, transparent); }
	.solid { display: block; flex: none; }
	.link { text-decoration: none; transition: box-shadow var(--dur-fast) var(--ease-out); }
	.link:hover { box-shadow: 0 0 0 1.5px currentColor; }
	.link:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
</style>
