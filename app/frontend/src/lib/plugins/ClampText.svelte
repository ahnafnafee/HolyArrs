<script lang="ts">
	// Long text cut to a few lines with More / Less (the fit-to-screen layout in app.css): a window keeps its size until the person asks for the rest.
	// fill: show as many whole lines as the space it is given holds; More (at the very end of that space) only when the text is really cut.
	import type { Snippet } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	let { lines = 4, fill: fillAsked = false, children }: { lines?: number; fill?: boolean; children: Snippet } = $props();
	// Fill only where the window has a fixed size (desktop); phones keep the plain line cut.
	const mq = typeof matchMedia === 'function' ? matchMedia('(min-width: 768px)') : null;
	let wide = $state(mq?.matches ?? true);
	$effect(() => {
		if (!mq) return;
		const on = () => (wide = mq.matches);
		mq.addEventListener('change', on);
		return () => mq.removeEventListener('change', on);
	});
	const fill = $derived(fillAsked && wide);
	let open = $state(false);
	let box = $state<HTMLElement>();
	let wrap = $state<HTMLElement>();
	let cut = $state(false);
	let maxH = $state<number | null>(null);
	// Room kept for the More button under the cut text.
	const MORE_ROOM = 28;
	$effect(() => {
		if (!box) return;
		void fill;
		const check = () => {
			if (!fill) return void (cut = !open && box!.scrollHeight > box!.clientHeight + 1);
			if (open || !wrap) return void ((cut = false), (maxH = null));
			const room = wrap.clientHeight;
			const full = box!.scrollHeight;
			if (full <= room + 1) return void ((cut = false), (maxH = null));
			const first = box!.firstElementChild ?? box!;
			const lh = parseFloat(getComputedStyle(first).lineHeight) || 20;
			cut = true;
			maxH = Math.max(1, Math.floor((room - MORE_ROOM) / lh)) * lh;
		};
		check();
		const ro = new ResizeObserver(check);
		ro.observe(box);
		if (wrap) ro.observe(wrap);
		return () => ro.disconnect();
	});
</script>

{#if fill}
	<div class="cwrap" bind:this={wrap}>
		<div class="clamp" class:cutoff={cut} style:max-height={maxH != null ? maxH + 'px' : null} bind:this={box}>{@render children()}</div>
		{#if cut || open}<button type="button" class="more xs" aria-expanded={open} onclick={() => (open = !open)}>{open ? t('discover.people.less') : t('discover.people.more')}</button>{/if}
	</div>
{:else}
	<div class="clamp" class:fit-clamp={!open} style:--fit-lines={lines} bind:this={box}>{@render children()}</div>
	{#if cut || open}<button type="button" class="more xs" aria-expanded={open} onclick={() => (open = !open)}>{open ? t('discover.people.less') : t('discover.people.more')}</button>{/if}
{/if}

<style>
	.clamp { min-width: 0; }
	.cwrap { display: flex; flex-direction: column; justify-content: space-between; gap: 4px; flex: 1; min-height: 0; min-width: 0; }
	.cutoff { overflow: hidden; }
	.more { justify-self: start; align-self: start; padding: 0; border: 0; background: none; color: var(--accent); font-weight: 600; cursor: pointer; }
	.more:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; border-radius: calc(4px * var(--radius-scale, 1)); }
</style>
