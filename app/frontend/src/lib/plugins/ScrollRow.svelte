<!-- One-line row (chips, tabs) that scrolls sideways: edge fades with arrows when more is hidden, mouse drag and wheel. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { reducedMotion } from '#lib/core/motion.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { wheelSideways } from './actions.ts';
	import { dragScroll } from '#lib/ui/drag-scroll.ts';
	import IconButton from '#lib/ui/IconButton.svelte';

	let { label, class: cls = '', testid, children }: { label: string; class?: string; testid?: string; children: Snippet } = $props();

	let track = $state<HTMLElement>();
	let back = $state(false);
	let fwd = $state(false);

	function measure() {
		if (!track) return;
		const left = Math.abs(track.scrollLeft);
		back = left > 2;
		fwd = left + track.clientWidth < track.scrollWidth - 2;
	}
	$effect(() => {
		if (!track) return;
		measure();
		const ro = new ResizeObserver(measure);
		ro.observe(track);
		for (const c of track.children) ro.observe(c);
		return () => ro.disconnect();
	});
	function page(dir: 1 | -1) {
		if (!track) return;
		const rtl = getComputedStyle(track).direction === 'rtl' ? -1 : 1;
		track.scrollBy({ left: dir * rtl * track.clientWidth * 0.8, behavior: reducedMotion() ? 'auto' : 'smooth' });
	}
	function reveal(e: FocusEvent) {
		(e.target as HTMLElement).scrollIntoView?.({ block: 'nearest', inline: 'nearest', behavior: reducedMotion() ? 'auto' : 'smooth' });
	}
</script>

<div class="ui-srow {cls}" class:back class:fwd>
	<div class="track" class:grab={back || fwd} bind:this={track} onscroll={measure} onfocusin={reveal} role="group" aria-label={label} data-testid={testid} use:dragScroll use:wheelSideways>
		{@render children()}
	</div>
	<span class="arrow left" class:hide={!back}><IconButton icon="chevronLeft" label={t('ui.shelf.scrollBack', { title: label })} variant="tinted" size="sm" tabindex={-1} tooltip={false} onclick={() => page(-1)} /></span>
	<span class="arrow right" class:hide={!fwd}><IconButton icon="chevronRight" label={t('ui.shelf.scrollForward', { title: label })} variant="tinted" size="sm" tabindex={-1} tooltip={false} onclick={() => page(1)} /></span>
</div>

<style>
	.ui-srow { position: relative; min-width: 0; --fade: 48px; }
	.track { display: flex; gap: var(--s-2); overflow-x: auto; scrollbar-width: none; padding-block: 2px; overscroll-behavior-x: contain; }
	.track > :global(*) { flex: none; }
	.track::-webkit-scrollbar { display: none; }
	.track.grab { cursor: grab; }
	.track:global(.dragging) { cursor: grabbing; user-select: none; }
	.track:global(.dragging) :global(*) { pointer-events: none; }
	.back .track { -webkit-mask-image: linear-gradient(to right, transparent, #000 var(--fade)); mask-image: linear-gradient(to right, transparent, #000 var(--fade)); }
	.fwd .track { -webkit-mask-image: linear-gradient(to left, transparent, #000 var(--fade)); mask-image: linear-gradient(to left, transparent, #000 var(--fade)); }
	.back.fwd .track { -webkit-mask-image: linear-gradient(to right, transparent, #000 var(--fade), #000 calc(100% - var(--fade)), transparent); mask-image: linear-gradient(to right, transparent, #000 var(--fade), #000 calc(100% - var(--fade)), transparent); }
	.arrow { position: absolute; top: 50%; translate: 0 -50%; display: flex; transition: opacity var(--dur-fast) var(--ease-out); }
	.arrow :global(.ui-ibtn) { box-shadow: var(--shadow-lift); background: var(--surface-1); color: var(--text); }
	.left { inset-inline-start: 0; }
	.right { inset-inline-end: 0; }
	.hide { opacity: 0; pointer-events: none; }
</style>
