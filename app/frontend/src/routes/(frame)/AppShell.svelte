<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { Snippet } from 'svelte';
	import { reducedMotion } from '#lib/core/motion.ts';
	import type { TopbarState } from './topbar-state.ts';

	// Page frame: sidebar (tablet and desktop), sticky top bar, content, and the phone tab bar. The content margin follows the sidebar width; on tablets an expanded sidebar floats over the content with a scrim.
	let {
		collapsed,
		overlay = false,
		topbarState,
		onscrim,
		sidebar,
		topbar,
		tabbar,
		children
	}: {
		/** The desktop sidebar shows icons only. */
		collapsed: boolean;
		/** The tablet sidebar is open over the content. */
		overlay?: boolean;
		topbarState?: TopbarState;
		onscrim?: () => void;
		sidebar: Snippet;
		topbar?: Snippet;
		tabbar?: Snippet;
		children: Snippet;
	} = $props();

	const topMode = $derived<TopbarState>(topbarState ?? (topbar ? 'bar' : 'none'));

	// Folding or opening the sidebar: the page takes its new width at once (one layout, so cards never re-flow frame by frame) and
	// then glides from where it was to its new place, in step with the sidebar edge. A click mid-glide starts from where the page is
	// on screen, so quick clicks reverse smoothly. The glide copies the sidebar's own width transition (duration and curve), so the two
	// stay in step whatever the theme's speed; off with reduced motion (that transition is 0s then) and on phones (no sidebar).
	let content = $state<HTMLElement>();
	let fromEdge: number | null = null;
	const startEdge = (el: HTMLElement) => {
		const r = el.getBoundingClientRect();
		return getComputedStyle(el).direction === 'rtl' ? r.right : r.left;
	};
	// Inline styles and a class on the top bar only, not a class on the page: a page class read by :has() restyled the whole page
	// (about 12ms with a theme on) on the first frame of the fold and again as it ended.
	const gliding = (el: HTMLElement, on: boolean) => {
		el.style.position = on ? 'relative' : '';
		if (el.parentElement) el.parentElement.style.overflowX = on ? 'clip' : '';
		el.querySelector(':scope > .ui-topbar')?.classList.toggle('glide-tail', on);
	};
	$effect.pre(() => {
		void collapsed;
		if (content) fromEdge = startEdge(content);
	});
	$effect(() => {
		void collapsed;
		const el = content;
		if (!el || fromEdge === null) return;
		el.getAnimations().forEach((a) => a.id === 'fold' && a.cancel());
		const dx = fromEdge - startEdge(el);
		fromEdge = null;
		const side = el.parentElement?.querySelector<HTMLElement>(':scope > .ui-sidebar');
		const sideCss = side ? getComputedStyle(side) : null;
		const ms = (parseFloat(sideCss?.transitionDuration ?? '') || 0) * 1000;
		if (Math.abs(dx) < 1 || ms <= 1 || window.innerWidth < 768 || reducedMotion()) return gliding(el, false);
		// A reversed glide takes as long as the distance left, like the sidebar's own width transition does, so the two stay in step.
		const css = getComputedStyle(el);
		const full = Math.abs(parseFloat(css.getPropertyValue('--sidebar-expanded')) - parseFloat(css.getPropertyValue('--sidebar-collapsed'))) || Math.abs(dx);
		gliding(el, true);
		const easing = sideCss?.transitionTimingFunction.split(/,(?![^(]*\))/)[0].trim() || 'ease-out';
		const a = el.animate([{ left: `${dx}px` }, { left: '0px' }], { duration: ms * Math.min(1, Math.abs(dx) / full), easing, id: 'fold' });
		a.onfinish = () => gliding(el, false);
	});
</script>

<div class="ui-shell" class:collapsed class:overlay data-topbar={topMode}>
	{@render sidebar()}
	{#if overlay}<button class="scrim" type="button" tabindex="-1" aria-label={t('frame.shell.closeSidebar')} onclick={onscrim}></button>{/if}
	<!-- The phone tab bar comes before the content in tab order (it is fixed at the bottom on screen). -->
	{#if tabbar}{@render tabbar()}{/if}
	<div class="content" bind:this={content}>
		{#if topbar}{@render topbar()}{/if}
		{@render children()}
	</div>
</div>

<style>
	/* The sidebar's width is set on the page's margin, not as a custom property on the shell: one changed there is inherited by
	   every element of the page, so each fold restyled the whole page on its first frame (38ms on Settings with a theme on).
	   Tablets always keep the narrow width; phones have no sidebar. */
	.ui-shell { min-height: 100dvh; }
	.content { min-width: 0; min-height: 100dvh; margin-inline-start: var(--sidebar-expanded); }
	@media (min-width: 1120px) {
		.ui-shell.collapsed > .content { margin-inline-start: var(--sidebar-collapsed); }
	}
	@media (min-width: 768px) and (max-width: 1119px) { .content { margin-inline-start: var(--sidebar-collapsed); } }
	/* The margin itself never eases (that would re-lay the page out every frame); the glide above moves the laid-out page instead.
	   `left` on a relative box, not a transform: a transform would make every fixed bar inside the page (save bar, panes) jump to
	   the page box for the length of the glide. The page's far edge is clipped meanwhile, so no sideways scrollbar flashes. */
	/* While the page glides in from the left (opening), its far edge is short of the screen edge; the top bar's tint and line run on
	   past it (clipped at the screen edge), so the strip above the page never shows a bare gap. */
	.content > :global(.ui-topbar.glide-tail)::after { content: ''; position: absolute; top: 0; bottom: -1px; inset-inline-start: 100%; width: 100vw; background: inherit; border-bottom: inherit; pointer-events: none; }
	/* The fold's own pace: never quicker than 240ms (a quick theme speed made the 188px move land in three frames, which read as a
	   jump), on a curve that eases out evenly instead of covering half the way in the first frame. Sidebar and page share it. */
	.ui-shell { --dur-fold: max(var(--dur), 240ms); --ease-fold: cubic-bezier(.33, 1, .68, 1); }
	:global(html[data-motion='reduce']) .ui-shell { --dur-fold: 0s; }
	@media (prefers-reduced-motion: reduce) { .ui-shell { --dur-fold: 0s; } }
	/* --frame-top is the top bar's strip: none without a top bar, or while it has glided away. */
	.ui-shell { --frame-top: var(--topbar); }
	.ui-shell:not([data-topbar='bar']) { --frame-top: 0px; }
	@media (min-width: 768px) {
		/* The sidebar's edge line starts under the top bar, so the corner reads as one piece; the top bar's rim would draw a line down the join. */
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .content > :global(.ui-topbar) { box-shadow: none !important; }
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .ui-shell > :global(.ui-sidebar:not(.overlay)) { border-inline-end-color: transparent; }
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .ui-shell > :global(.ui-sidebar:not(.overlay))::after {
			content: ''; position: absolute; inset-inline-end: 0; top: var(--edge-top, var(--frame-top)); bottom: 0; width: 1px; background: var(--line); pointer-events: none; transition: top var(--dur) var(--ease-out);
		}
		/* A page that draws its own top row (Library, Downloads, History: .topbar in the page): the edge line starts under that row, as it does on Home. */
		.ui-shell[data-topbar='page'] { --frame-top: 0px; --edge-top: var(--topbar); }
	}
	.scrim { position: fixed; inset: 0; z-index: 39; background: var(--scrim); border: 0; animation: fade var(--dur-fast) var(--ease-out) both; }
	@keyframes fade { from { opacity: 0; } }
	/* Ultrawide: keep the page in a centred column instead of stretching edge to edge. */
	@media (min-width: 2100px) { .content > :global(main) { max-width: 1800px; margin-inline: auto; } }
	@media (max-width: 767px) { .content { margin-inline-start: 0; } .scrim { display: none; } }
</style>
