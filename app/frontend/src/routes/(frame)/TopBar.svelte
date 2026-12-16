<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import IconButton from '#lib/ui/IconButton.svelte';
	import { barTools, barLead } from '#lib/core/search-field.svelte.ts';
	import { SearchField, topBar, cameFrom, pageLabel, type CameFrom } from '#lib/discover/index.ts';
	import { afterNavigate } from '$app/navigation';
	import { topCrumbs } from '#lib/core/top-crumbs.svelte.ts';
	import { page } from '$app/state';
	import { appPath } from '#lib/core/paths.ts';

	// The 56px translucent bar above the content (tablet and desktop): sidebar toggle when collapsed, back and forward on detail pages, and the one search field in the centre.
	let {
		showToggle,
		controls,
		ontoggle,
		history = false,
		searchKey,
		toggle = $bindable()
	}: {
		showToggle: boolean;
		controls: string;
		ontoggle: () => void;
		history?: boolean;
		searchKey: string;
		toggle?: HTMLElement;
	} = $props();

	// The Settings home has its own search row (with Finish setup beside it), so the bar leaves its field out there.
	const settingsHome = $derived(appPath(page.url.pathname) === '/settings');

	// Where you came from (read after each move, once the layout has noted it) and this page's name.
	let from = $state<CameFrom | null>(null);
	let titleName = $state('');
	// After stepping back: the scroll to return to, kept until the page has grown tall enough (rows that load late would otherwise leave you higher up than where you were).
	let pendingY: number | null = null;
	afterNavigate(() => {
		from = cameFrom();
		titleName = pageLabel(document.title);
		const y = pendingY;
		pendingY = null;
		if (y === null) return;
		const until = performance.now() + 4000;
		const step = () => {
			if (document.documentElement.scrollHeight >= y + window.innerHeight || performance.now() > until) {
				window.scrollTo(0, y);
				return;
			}
			window.scrollTo(0, y);
			requestAnimationFrame(step);
		};
		requestAnimationFrame(step);
	});
	$effect(() => {
		const mo = new MutationObserver(() => (titleName = pageLabel(document.title)));
		mo.observe(document.head, { childList: true, characterData: true, subtree: true });
		return () => mo.disconnect();
	});
	const first = $derived(from?.label ? { label: from.label, href: from.path, back: true } : topCrumbs.parent ? { ...topCrumbs.parent, back: false } : null);
	const here = $derived(topCrumbs.here || titleName);
	// The first link steps back (scroll and filters come back with it); a page opened fresh goes to its parent.
	function stepBack(e: MouseEvent) {
		if (!first?.back || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
		e.preventDefault();
		pendingY = from?.y ?? null;
		window.history.back();
	}
</script>

<header class="ui-topbar" class:away={topBar.hidden}>
	<div class="lead">
		<!-- The toggle stays in the page and eases in and out with the sidebar fold (the sidebar's own toggle fades the other way), so
		     the bar never pops; hidden, it is inert and out of the tab order. -->
		<div class="glass nav" class:off={!showToggle && !history}>
			<span class="tslot" class:shown={showToggle} inert={!showToggle}><IconButton bind:node={toggle} icon="sidebar" label={t('frame.sidebar.show')} aria-expanded={false} aria-controls={controls} onclick={ontoggle} /></span>
			{#if history}
				<IconButton icon="chevronLeft" label={t('frame.top.back')} onclick={() => window.history.back()} />
				<IconButton icon="chevronRight" label={t('frame.top.forward')} onclick={() => window.history.forward()} />
			{/if}
		</div>
		{#if history && (first || here)}
			<nav class="crumbs" aria-label={t('frame.top.breadcrumb')} data-testid="top-crumbs">
				{#if first}<a href={first.href} onclick={stepBack}>{first.label}</a><span class="sep" aria-hidden="true">›</span>{/if}
				{#if here}<span class="here" aria-current="page" title={here}>{here}</span>{/if}
			</nav>
		{/if}
	</div>
	<div class="centre">{#if barLead.snippet}<div class="blead" data-testid="top-page-lead">{@render barLead.snippet()}</div>{/if}{#if !settingsHome}<SearchField {searchKey} />{/if}{#if barTools.snippet}<div class="btools" data-testid="top-page-tools">{@render barTools.snippet()}</div>{/if}</div>
	<div class="trail"></div>
</header>

<style>
	.centre:has(.btools), .centre:has(.blead) { display: flex; align-items: center; gap: 8px; }
	.blead { display: flex; flex: none; align-items: center; }
	.btools { display: flex; flex: none; align-items: center; gap: 8px; }
	/* A page's passing extra (e.g. Update all) hangs after the tools, out of the flow, so the search and its buttons never move between tabs.
	   Narrower windows have no room past the tools, so there it stays in the flow. */
	.btools { position: relative; }
	.btools > :global(.bextra) { white-space: nowrap; }
	@media (min-width: 1280px) { .btools > :global(.bextra) { position: absolute; inset-inline-start: calc(100% + 8px); top: 50%; translate: 0 -50%; } }
	.ui-topbar {
		position: sticky; top: 0; z-index: 30; height: var(--topbar); display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; gap: 12px;
		padding: 0 var(--gutter); background: var(--sidebar-bg); border-bottom: 1px solid var(--line);
	}
	/* The blur sits on a layer behind the bar, not on the bar itself: a backdrop-filter on the bar would make it a backdrop root, so the search dropdown's own glass could not see the page below and the page showed through it. */
	.ui-topbar::before { content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none; backdrop-filter: saturate(180%) blur(20px); -webkit-backdrop-filter: saturate(180%) blur(20px); }
	:global(html.over-hero) .ui-topbar::before { -webkit-backdrop-filter: none; backdrop-filter: none; }
	/* Glides with the pills (--bar-glide, app.css): transform only, no fade. */
	.ui-topbar { will-change: transform; }
	.ui-topbar.away { transform: translateY(-100%); pointer-events: none; }
	/* Over a page hero the bar is see-through (no glass, no line); the glass fades in once the hero has scrolled by. */
	.ui-topbar { transition: transform var(--bar-glide), background-color var(--dur-slow) var(--ease-out), border-color var(--dur-slow) var(--ease-out); }
	/* Over the poster wall the bar is lighter glass, so the wall shows through like the page. */
	:global(html:has([data-poster-wall])) .ui-topbar { background-color: color-mix(in srgb, var(--bg) 62%, transparent); border-bottom-color: color-mix(in srgb, var(--text) 8%, transparent); }
	:global(html.over-hero) .ui-topbar { background-color: transparent; border-bottom-color: transparent; -webkit-backdrop-filter: none; backdrop-filter: none; }
	@media (prefers-reduced-motion: reduce) { .ui-topbar { transition: none; } }
	.lead, .trail { display: flex; align-items: center; gap: 4px; min-width: 0; }
	.lead { container: lead / inline-size; }
	/* Where you are, in quiet text after the arrows; hidden where the bar is narrow. */
	/* A glass pill, so the trail stays readable over any hero frame, bright or black, in both themes. */
	/* Same glass as the search field: translucent, blurred, soft shadow. */
	.glass, .crumbs { border-radius: var(--r-pill); background: color-mix(in srgb, var(--surface-2) 70%, transparent); box-shadow: 0 8px 24px color-mix(in srgb, var(--shade, #000) 18%, transparent), 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); }
	.nav { display: flex; align-items: center; height: 44px; padding: 0 2px; transition: opacity var(--dur-fast) var(--ease-out), scale var(--dur) var(--ease-out), visibility 0s linear 0s; }
	.nav.off { opacity: 0; scale: 0.9; visibility: hidden; transition: opacity var(--dur-fast) var(--ease-out), scale var(--dur) var(--ease-out), visibility 0s linear var(--dur-fast); }
	/* The toggle's slot opens and closes (0fr to 1fr) with the fold, so the back and forward arrows slide over instead of jumping. */
	.tslot { display: grid; grid-template-columns: 1fr; transition: grid-template-columns var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), opacity var(--dur-fast) var(--ease-out), visibility 0s linear 0s; }
	.tslot > :global(*) { min-width: 0; }
	.tslot:not(.shown) > :global(*) { overflow: hidden; }
	/* "shown", not "on": app.css asks html:has(.slim-wrap.on), so any "on" class flipping restyled the whole page as the fold began. */
	/* The button inside keeps its 36px, so 0fr alone left a blank gap before the arrows; max-width takes it to nothing. */
	.tslot { max-width: 44px; transition-property: grid-template-columns, max-width, opacity, visibility; }
	.tslot:not(.shown) { max-width: 0; overflow: hidden; }
	.tslot:not(.shown) { grid-template-columns: 0fr; opacity: 0; visibility: hidden; transition: grid-template-columns var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), opacity var(--dur-fast) var(--ease-out), visibility 0s linear var(--dur-fold, var(--dur)); }
	.crumbs { display: flex; align-items: center; flex: 0 1 auto; min-width: 0; max-width: 100%; margin-inline-start: 8px; height: 44px; padding: 0 18px; font: 500 13px/1 var(--font-ui); color: var(--text-muted); white-space: nowrap; }
	/* The place you came from gives way (with an ellipsis) before this page's name collapses. */
	.crumbs a { display: block; line-height: 24px; min-width: 0; max-width: 16vw; overflow: hidden; text-overflow: ellipsis; color: var(--text-muted); text-decoration: none; transition: color var(--dur-fast) var(--ease-out); }
	.crumbs a:hover { color: var(--text); }
	.crumbs .sep { margin: 0 6px; opacity: .5; }
	/* The page name stays on one line (the full name is in its title); where the bar is tight the place you came from steps out first, so neither is cut to a couple of letters. The search stays centred. */
	/* The page name shows whole (up to 240px, then an ellipsis): the bar's left side grows for it, and the search steps right if it must, instead of the name shrinking to "Imp…". */
	.crumbs .here { display: block; flex: none; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; width: max-content; max-width: 240px; line-height: 24px; color: var(--text); font-weight: 600; }
	.crumbs { flex: none; padding-inline: 14px; }
	/* A size container cannot grow with its content, so the left side is a plain box that the grid widens for the name. */
	.lead { min-width: max-content; container-type: normal; }
	@container lead (max-width: 380px) { .crumbs a, .crumbs .sep { display: none; } }
	@media (max-width: 1099px) { .crumbs { display: none; } }
	@media (max-width: 767px) { .ui-topbar { display: none; } }
</style>
