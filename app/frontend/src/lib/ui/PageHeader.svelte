<script lang="ts">
	// Page title with optional subtitle and actions, plus a small title bar that appears on phones when scrolled.
	import type { Snippet } from 'svelte';
	import Icon from './Icon.svelte';
	import { embedded } from './embedded.ts';

	let {
		title,
		subtitle,
		actions,
		size = 'large'
	}: { title: string; subtitle?: string; back?: { href: string; label: string }; actions?: Snippet; size?: 'large' | 'title1' } = $props();

	const inner = embedded();
	// Watches the big title; once it scrolls above the screen the mini bar shows.
	let head = $state<HTMLElement>();
	let shrunk = $state(false);
	$effect(() => {
		if (!head || typeof IntersectionObserver === 'undefined') return;
		const io = new IntersectionObserver(([e]) => (shrunk = !e.isIntersecting && e.boundingClientRect.top < 0), { threshold: 0 });
		io.observe(head);
		return () => io.disconnect();
	});
</script>

{#if inner}
<div class="ui-inner-head">
	<h2>{title}</h2>
	{#if actions}<div class="actions">{@render actions()}</div>{/if}
</div>
{:else}
<div class="mini" class:show={shrunk} aria-hidden="true">{title}</div>
<header class="ui-head {size}">
	<div class="row">
		<div class="titles">
			<h1 bind:this={head}>{title}</h1>
			{#if subtitle}<p>{subtitle}</p>{/if}
		</div>
		{#if actions}<div class="actions">{@render actions()}</div>{/if}
	</div>
</header>
{/if}

<style>
	.ui-inner-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin: 36px 0 14px; }
	.ui-inner-head h2 { font: var(--t-title3, 600 20px/1.3 var(--font-ui)); }
	.ui-head { margin-bottom: 24px; }
	.row { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 12px 16px; }
	.titles { min-width: 0; }
	/* Particle themes: a soft halo of the page colour keeps the drawing from running through the page title. */
	:global(:root[data-particles]:not([data-particles-off], [data-particles-idle], [data-motion='reduce'])) .titles { text-shadow: 0 0 6px var(--bg), 0 0 12px var(--bg), 0 0 18px var(--bg); }
	/* Main page title: 30px/700 on every page (Settings pages set their own 20px/600). */
	h1 { font: var(--t-large-title); font-size: 30px; letter-spacing: var(--t-large-title-track); text-wrap: balance; }
	.title1 h1 { font: var(--t-title1); letter-spacing: var(--t-title1-track); }
	p { margin-top: 4px; color: var(--text-muted); font: var(--t-body); max-width: 62ch; }
	.actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
	/* Phone only bar that fades in once the page title has scrolled away. */
	.mini { display: none; }
	@media (max-width: 767px) {
		.mini {
			display: block; position: fixed; z-index: 25; inset: 0 0 auto; height: calc(44px + env(safe-area-inset-top)); padding: env(safe-area-inset-top) 56px 0;
			line-height: 44px; text-align: center; font: var(--t-headline); white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
			background: var(--sidebar-bg); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px);
			color: var(--text); border-bottom: 1px solid var(--line); opacity: 0; visibility: hidden; translate: 0 -6px; pointer-events: none;
			transition: opacity var(--dur-fast) var(--ease-out), translate var(--dur-fast) var(--ease-out), visibility 0s linear var(--dur-fast);
		}
		.mini.show { opacity: 1; visibility: visible; translate: 0 0; transition-delay: 0s; }
	}
</style>
