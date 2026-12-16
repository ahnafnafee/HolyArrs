<!-- The theme's backdrop (theme JSON "backdrop", per mode): a picture, or a looping video with that picture as its still, behind the
     whole page, from the theme's own files (assetUrl). A taller picture on phones when the theme brings one. A wash of the page colour
     over it keeps text readable (wash at the top, washMid at washMidAt%, washEnd at the bottom). Only the mode in use is fetched. A still
     picture instead of the video under Reduce motion (device or app), with Show particles off, when the device asks to save data or
     for less transparency; paused while the tab is hidden. Decorative: hidden from screen readers, no pointer, no controls. -->
<script lang="ts">
	import { assetUrl, type Section, type ThemeFile } from './theme-file.ts';
	import { mediaUrl } from './theme-custom.svelte.ts';

	let { file, dark, still, hidden }: { file: ThemeFile; dark: boolean; still: boolean; hidden: boolean } = $props();

	const saveData = typeof navigator !== 'undefined' && !!(navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData;
	// Less transparency asked for: a still picture, so nothing moves behind the see-through cards.
	const lessGlass = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-transparency: reduce)').matches;
	const mode = $derived(dark ? 'dark' : 'light');
	const b = $derived<Section | undefined>(file.backdrop?.[mode]);
	const url = (k: string) => (b && typeof b[k] === 'string' ? assetUrl(file, b[k] as string) : '');
	const image = $derived(url('image'));
	const phone = $derived(url('phoneImage'));
	const videoUrl = $derived(url('video'));
	const moving = $derived(!!videoUrl && !still && !saveData && !lessGlass);
	const mix = (n: unknown) => (Number(n) > 0 ? `color-mix(in srgb, var(--bg) ${Number(n)}%, transparent)` : 'transparent');
	const wash = $derived.by(() => {
		if (!b || (b.wash === undefined && b.washEnd === undefined)) return 'none';
		const stops = [mix(b.wash)];
		if (b.washMid !== undefined) stops.push(`${mix(b.washMid)} ${Number(b.washMidAt ?? 50)}%`);
		stops.push(mix(b.washEnd));
		return `linear-gradient(${stops.join(', ')})`;
	});
	// A person's own picture or video for this mode, in place of the theme's.
	const own = $derived(file.custom?.bg?.[mode]);
	const ownUrl = $derived(own && own.type !== 'none' ? mediaUrl(own.file) : '');
	const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
	let video = $state<HTMLVideoElement | null>(null);

	$effect(() => {
		const v = video;
		if (!v) return;
		// Muted before play, so every browser allows it to start on its own.
		v.muted = true;
		if (hidden) v.pause();
		else v.play().catch(() => {});
	});
</script>

{#if own && ownUrl}
	<div class="tank own" class:drift={own.drift && !still && !reduce} aria-hidden="true" data-testid="theme-backdrop" data-mode={mode} data-own="true" style:--fit={own.fit} style:--anchor={own.pos} style:--blur="{own.blur}px" style:--wash="color-mix(in srgb, var(--bg) {own.wash}%, transparent)">
		{#if own.type === 'video' && !still && !saveData}
			<video bind:this={video} src={ownUrl} muted autoplay loop playsinline disablepictureinpicture disableremoteplayback tabindex="-1"></video>
		{:else if own.type === 'picture'}
			<img src={ownUrl} alt="" decoding="async" />
		{:else}
			<video src={ownUrl} muted playsinline preload="metadata" tabindex="-1"></video>
		{/if}
	</div>
{:else if b && (image || videoUrl)}
	<div class="tank" aria-hidden="true" data-testid="theme-backdrop" data-mode={mode} data-moving={moving} data-minimal={b.minimal ?? 'show'} style:--anchor={String(b.anchor ?? '50% 100%')} style:--wash={wash}>
		{#if moving}
			{#key videoUrl}
				<video bind:this={video} src={videoUrl} poster={image || undefined} muted autoplay loop playsinline disablepictureinpicture disableremoteplayback preload="metadata" tabindex="-1"></video>
			{/key}
		{:else if image}
			<picture>
				{#if phone}<source media="(max-aspect-ratio: 4/5)" srcset={phone} />{/if}
				<img src={image} alt="" decoding="async" />
			</picture>
		{/if}
	</div>
{/if}

<style>
	/* Behind the particle canvas (also -1, but later in the page). */
	.tank { position: fixed; inset: 0; z-index: -1; overflow: hidden; pointer-events: none; background: var(--bg); }
	.tank video, .tank img { display: block; width: 100%; height: 100%; object-fit: cover; object-position: var(--anchor); }
	.tank::after { content: ''; position: absolute; inset: 0; background: var(--wash, none); }
	:global(html[data-look='minimal']) .tank[data-minimal='hide'] { display: none; }
	.own video, .own img { object-fit: var(--fit, cover); object-position: var(--anchor); filter: blur(var(--blur, 0)); scale: 1.04; }
	.own.drift video, .own.drift img { animation: own-drift 40s ease-in-out infinite alternate; }
	@keyframes own-drift { from { translate: -1.5% -1% } to { translate: 1.5% 1% } }
	@media (prefers-reduced-motion: reduce) { .own.drift video, .own.drift img { animation: none; } }
	:global(html[data-motion='reduce']) .own.drift :is(video, img) { animation: none; }
</style>
