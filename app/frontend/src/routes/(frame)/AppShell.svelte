<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { Snippet } from 'svelte';
	import { reducedMotion } from '#lib/core/motion.ts';

	// Page frame: sidebar (tablet and desktop), sticky top bar, content, and the phone tab bar. The content margin follows the sidebar width; on tablets an expanded sidebar floats over the content with a scrim.
	let {
		collapsed,
		overlay = false,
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
		onscrim?: () => void;
		sidebar: Snippet;
		topbar?: Snippet;
		tabbar?: Snippet;
		children: Snippet;
	} = $props();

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

<div class="ui-shell" class:collapsed class:overlay>
	<!-- One frosted layer behind the sidebar and the top bar together (an L): the two bars blur the same backdrop once, so where they
	     meet there is no seam, even over a moving backdrop. The bars keep their own tint and lines on top. -->
	<div class="ui-frame" aria-hidden="true"></div>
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
	/* The sidebar's width is set on the two boxes that follow it (the page's margin, the frame layer's --space), not as a custom
	   property on the shell: one changed there is inherited by every element of the page, so each fold restyled the whole page on
	   its first frame (38ms on Settings with a theme on). Tablets always keep the narrow width; phones have no sidebar. */
	.ui-shell { min-height: 100dvh; }
	.content { min-width: 0; min-height: 100dvh; margin-inline-start: var(--sidebar-expanded); }
	.ui-frame { --space: var(--sidebar-expanded); }
	@media (min-width: 1120px) {
		.ui-shell.collapsed > .content { margin-inline-start: var(--sidebar-collapsed); }
		.ui-shell.collapsed > .ui-frame { --space: var(--sidebar-collapsed); }
	}
	@media (min-width: 768px) and (max-width: 1119px) { .content { margin-inline-start: var(--sidebar-collapsed); } .ui-frame { --space: var(--sidebar-collapsed); } }
	/* The margin itself never eases (that would re-lay the page out every frame); the glide above moves the laid-out page instead.
	   `left` on a relative box, not a transform: a transform would make every fixed bar inside the page (save bar, panes) jump to
	   the page box for the length of the glide. The page's far edge is clipped meanwhile, so no sideways scrollbar flashes. */
	/* While the page glides in from the left (opening), its far edge is short of the screen edge; the top bar's tint and line run on
	   past it (clipped at the screen edge), so the frosted strip above the page never shows a bare gap. */
	.content > :global(.ui-topbar.glide-tail)::after { content: ''; position: absolute; top: 0; bottom: -1px; inset-inline-start: 100%; width: 100vw; background: inherit; border-bottom: inherit; pointer-events: none; }
	/* The fold's own pace: never quicker than 240ms (a quick theme speed made the 188px move land in three frames, which read as a
	   jump), on a curve that eases out evenly instead of covering half the way in the first frame. Sidebar, frame and page share it. */
	.ui-shell { --dur-fold: max(var(--dur), 240ms); --ease-fold: cubic-bezier(.33, 1, .68, 1); }
	:global(html[data-motion='reduce']) .ui-shell { --dur-fold: 0s; }
	@media (prefers-reduced-motion: reduce) { .ui-shell { --dur-fold: 0s; } }
	/* The shared frame layer. --frame-top is the top bar's strip: none without a top bar, while it has glided away, or over a page
	   hero (the bar is clear there). */
	.ui-shell { --frame-top: var(--topbar); }
	.ui-shell:not(:has(.content > :global(.ui-topbar))), .ui-shell:has(.content > :global(.ui-topbar.away)) { --frame-top: 0px; }
	.ui-frame { display: none; }
	@property --frame-s { syntax: '<length>'; inherits: false; initial-value: 0px; }
	@property --frame-h { syntax: '<length>'; inherits: false; initial-value: 0px; }
	@media (min-width: 768px) {
		.ui-frame {
			--frame-s: var(--space); --frame-h: var(--frame-top);
			display: block; position: fixed; inset: 0; z-index: 29; pointer-events: none;
			-webkit-backdrop-filter: var(--frame-filter); backdrop-filter: var(--frame-filter);
			clip-path: polygon(0 0, 100% 0, 100% var(--frame-h), var(--frame-s) var(--frame-h), var(--frame-s) 100%, 0 100%);
			/* The measures ease, not the clip-path: a half-way clip-path does not count as the same shape when a quick second click turns the
			   fold round, so it ran the full time again and the glass trailed the sidebar edge by up to 90px. */
			transition: --frame-s var(--dur-fold) var(--ease-fold), --frame-h var(--dur) var(--ease-out);
		}
		/* Moving between pages never animates the strip (the bar keeps its size); only the bar gliding away does. */
		.ui-shell:not(:has(.content > :global(.ui-topbar.away))) > .ui-frame { transition: --frame-s var(--dur-fold) var(--ease-fold); }
		:global(:root[dir='rtl']) .ui-frame { clip-path: polygon(100% 0, 0 0, 0 var(--frame-h), calc(100% - var(--frame-s)) var(--frame-h), calc(100% - var(--frame-s)) 100%, 100% 100%); }
		/* The bars give up their own blur to the shared layer (theirs would each sample a different patch of the backdrop). The sidebar's
		   edge line starts under the top bar, so the corner reads as one piece; the top bar's rim would draw a line down the join. */
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .ui-shell > :global(.ui-sidebar:not(.overlay)),
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .content > :global(.ui-topbar),
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .content > :global(.ui-topbar)::before { -webkit-backdrop-filter: none !important; backdrop-filter: none !important; }
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .content > :global(.ui-topbar) { box-shadow: none !important; }
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .ui-shell > :global(.ui-sidebar:not(.overlay)) { border-inline-end-color: transparent; }
		:global(:root:not([data-frosted][data-floating-bars]:not([data-look='minimal']))) .ui-shell > :global(.ui-sidebar:not(.overlay))::after {
			content: ''; position: absolute; inset-inline-end: 0; top: var(--edge-top, var(--frame-top)); bottom: 0; width: 1px; background: var(--line); pointer-events: none; transition: top var(--dur) var(--ease-out);
		}
		/* A page that draws its own top row (Library, Downloads, History: .topbar in the page) is solid like the top bar above (tokens.css), so the
		   frame layer has no strip over it (it would sit above the page, which is its own stacking context, and blur the row's controls). Only the
		   sidebar's edge line starts under the row, so the corner reads as it does on Home. */
		.ui-shell:has(.content :global(:is(.toolbar.topbar, .strip.hdr.topbar))) { --frame-top: 0px; --edge-top: var(--topbar); }
		/* Floating bars stand apart, each with its own glass. */
		:global(:root[data-frosted][data-floating-bars]:not([data-look='minimal'])) .ui-frame { display: none; }
	}
	.scrim { position: fixed; inset: 0; z-index: 39; background: var(--scrim); border: 0; animation: fade var(--dur-fast) var(--ease-out) both; }
	@keyframes fade { from { opacity: 0; } }
	/* Ultrawide: keep the page in a centred column instead of stretching edge to edge. */
	@media (min-width: 2100px) { .content > :global(main) { max-width: 1800px; margin-inline: auto; } }
	@media (max-width: 767px) { .content { margin-inline-start: 0; } .scrim { display: none; } }
</style>
