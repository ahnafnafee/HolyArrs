<script lang="ts">
	// The loading screen's mark with the ring that turns round it (PageLoader, the update screen).
	import BrandMark from './BrandMark.svelte';
	import { loaderBoxStyle, loaderMarkPx, loaderMarkStyle } from './loader-mark.ts';
	/** `still` stops the ring, for a screen that has ended. */
	let { still = false }: { still?: boolean } = $props();
</script>

<div class="ow" style={loaderBoxStyle} aria-hidden="true">
	<svg viewBox="0 0 100 100"><circle class="rd" cx="50" cy="50" r="46" fill="none" stroke="var(--logo-track)" stroke-width="1.6" /><rect class="sq" x="4" y="4" width="92" height="92" fill="none" stroke="var(--logo-track)" stroke-width="1.6" /></svg>
	<span class="ms" class:still style={loaderMarkStyle}><BrandMark size={loaderMarkPx} at="loading" /></span>
	{#if !still}<svg class="rs" viewBox="0 0 100 100"><circle class="rd" cx="50" cy="50" r="46" fill="none" stroke="var(--logo-ring)" stroke-width="1.8" stroke-linecap="round" stroke-dasharray="60 229" /><rect class="sq run" x="4" y="4" width="92" height="92" pathLength="100" fill="none" stroke="var(--logo-ring)" stroke-width="2.4" stroke-dasharray="20 80" /></svg>{/if}
</div>

<style>
	svg { position: absolute; inset: 0; width: 100%; height: 100%; overflow: visible; }
	/* Only this will-change is worth it: the ring spins forever. */
	.rs { animation: pl-turn 1.17s linear infinite; will-change: transform; }
	/* Classic controls (Retro): a square track and a dash that runs round it, in place of the ring. */
	.sq { display: none; }
	:global(:root[data-controls='classic']) .sq { display: inline; }
	:global(:root[data-controls='classic']) .rd { display: none; }
	:global(:root[data-controls='classic']) .rs { animation: none; }
	:global(:root[data-controls='classic']) .run { animation: pl-run 1.6s linear infinite; }
	@keyframes pl-run { to { stroke-dashoffset: -100; } }
	.ms { display: block; animation: pl-breathe 2.6s ease-in-out infinite; }
	.ms.still { animation: none; }
	/* The mark (with the theme's hat or a person's own decoration) is BrandMark, placed by loader-mark.ts. */
	@keyframes pl-turn { to { transform: rotate(360deg); } }
	@keyframes pl-breathe { 0%, 100% { opacity: .8; } 50% { opacity: 1; } }
	@keyframes pl-pulse { 50% { opacity: .4; } }
	@media (prefers-reduced-motion: reduce) {
		/* Pulse instead of spin; important beats the base rule. */
		.rs { animation: pl-pulse 1.6s ease-in-out infinite !important; animation-duration: 1.6s !important; animation-iteration-count: infinite !important; }
		.ms { animation: none !important; }
	}
</style>
