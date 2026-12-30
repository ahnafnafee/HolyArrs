<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { registerPageTopbar } from '#lib/core/top-crumbs.svelte.ts';
	// History page: a search bar, a Filter box and a Live icon, in the same top bar as the Library (steps, type, who, dates, Source). Active filters show as removable chips. Routine work is left out. Every filter lives in the address, so Back and links show the same list. Old ?look= and ?acts= links are ignored.
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import DlFind from './DlFind.svelte';
	import List from './HistoryList.svelte';
	import FilterWin from './HistoryFilterWin.svelte';
	import DetailActions from './HistoryActions.svelte';
	import { dateRangeProblem, readFilter, type HistoryFilter } from './history.ts';
	import { idList, indexerMatches, memberMatches } from './history-filter.ts';
	import { fineCheck } from './history-tabs.ts';
	import { clearChips, dirQuery, readSearch, searchChips, stepKinds, textMatches, typeMatches, whoMatches } from './history-search.ts';
	import { dlTop } from './dl-top.svelte.ts';
	import { searchShortcut } from './keys.ts';
	import { onMount, untrack } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { api } from '../core/api.ts';
	import { live } from '../core/live.svelte.ts';
	import type { EventRecord, TitleView } from '../core/types.ts';
	import { session } from '../core/session.svelte.ts';

	let { titleById, people, me }: { titleById: Map<number, TitleView>; people: Map<number, string>; me?: number } = $props();

	const st = $derived(readSearch(page.url.searchParams));
	// Owners and admins can narrow to one Source's grabs and pauses; feed checks stay hidden.
	// ?source= holds one Indexer id (the server narrows to it) or several, which are matched by name here; ?member= holds the picked people.
	const srcIds = $derived(idList(page.url.searchParams.get('source')));
	const srcId = $derived(srcIds.length === 1 ? srcIds[0] : undefined);
	const members = $derived(idList(page.url.searchParams.get('member')));
	let sources = $state<{ id: number; name: string }[]>([]);
	const srcNames = $derived(srcIds.map((id) => sources.find((x) => x.id === id)?.name).filter((n): n is string => !!n));
	const srcName = $derived(srcNames.length === srcIds.length ? srcNames.join(', ') : t('downloads.hpage.oneSource'));
	// Links from a title or episode page keep the list to that title (?title=, ?episode=).
	const link = $derived(readFilter(page.url.searchParams));
	let episodeName = $state('');
	const chips = $derived([
		...(link.title ? [{ key: 'title', label: titleById.get(link.title)?.name ?? t('downloads.hpage.oneTitle'), change: { title: undefined, episode: undefined } }] : []),
		...(link.episode ? [{ key: 'episode', label: episodeName || t('downloads.hpage.oneEpisode'), change: { episode: undefined } }] : []),
		...searchChips(st).filter((c) => !(c.key === 'who' && members.length)),
		...(members.length ? [{ key: 'member', label: members.length === 1 ? (people.get(members[0]) ?? t('downloads.hf.nMembers', { n: 1 })) : t('downloads.hf.nMembers', { n: members.length }), change: { who: undefined, member: undefined } }] : []),
		...(srcIds.length ? [{ key: 'source', label: srcName, change: { source: undefined } }] : [])
	]);
	const kinds = $derived(stepKinds(st.steps));
	// The server filters by title id, so text naming one Library title exactly is sent as that id.
	const exact = $derived.by(() => {
		const t = st.q.trim().toLowerCase();
		if (!t) return undefined;
		const hits = [...titleById.values()].filter((x) => x.name.toLowerCase() === t);
		return hits.length === 1 ? hits[0].id : undefined;
	});
	const filter = $derived<HistoryFilter>({ title: link.title ?? exact, episode: link.episode, from: st.from, to: st.to, source: srcId, hideFeed: true, groups: [], limit: 200, offset: 0 });
	const keep = $derived.by(() => {
		const { q, type, who } = st;
		// "Failed" asks for every Library folder check; checks that found the folder fine stay out.
		const fails = st.steps.includes('failed');
		const names = srcIds.length > 1 ? srcNames : [];
		if (!q.trim() && !type && !who && !fails && !members.length && !names.length) return undefined;
		return (e: EventRecord) => !(fails && fineCheck(e)) && (exact && !link.title ? true : textMatches(e, q, people)) && typeMatches(e.TitleID ? titleById.get(e.TitleID)?.kind : undefined, type) && whoMatches(e, who, me) && memberMatches(e, members) && indexerMatches(e, names);
	});
	const problem = $derived(dateRangeProblem(st) ? t('downloads.hpage.dateProblem') : '');
	const filtered = $derived(chips.length > 0 || !!st.q.trim());
	const empty = $derived(
		problem
			? { title: problem, text: '' }
			: filtered
				? { title: t('downloads.hpage.nothingMatches'), text: '' }
				: { title: t('downloads.hpage.noEvents'), text: '' }
	);
	const clearAll = () => {
		text = '';
		set({ ...clearChips, member: undefined, q: undefined, title: undefined, episode: undefined });
	};

	function set(change: Record<string, string | undefined>) {
		void goto(page.url.pathname + dirQuery(page.url.searchParams, change), { replace: true, reset: false });
	}

	// The search box writes ?q= shortly after typing stops, and follows the address (Back, links).
	let text = $state(page.url.searchParams.get('q') ?? '');
	$effect(() => {
		const q = page.url.searchParams.get('q') ?? '';
		if (untrack(() => text.trim()) !== q) text = q;
	});
	let timer: ReturnType<typeof setTimeout> | undefined;
	function typed(v: string) {
		text = v;
		clearTimeout(timer);
		timer = setTimeout(() => set({ q: v.trim() || undefined }), 250);
	}
	// Ctrl K and / focus this page's own search, as on Downloads and Library; History has no shared top bar.
	function findKey(e: KeyboardEvent) {
		const t = e.target as HTMLElement | null;
		const inField = !!t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
		const inDialog = !!t?.closest?.('[role="dialog"], dialog, [popover]:popover-open') || !!document.querySelector('dialog[open]');
		// In the Filter or a sheet the shortcut does nothing, so it never leaves History for the app-wide search.
		if (inDialog && searchShortcut(e, inField, false)) {
			e.preventDefault();
			e.stopImmediatePropagation();
			return;
		}
		if (!searchShortcut(e, inField, inDialog)) return;
		e.preventDefault();
		e.stopImmediatePropagation();
		const findEl = document.querySelector<HTMLInputElement>('[data-testid="history-find"] input, input[data-testid="history-find"]');
		findEl?.focus();
		findEl?.select();
	}
	$effect(() => {
		window.addEventListener('keydown', findKey, true);
		return () => window.removeEventListener('keydown', findKey, true);
	});

	onMount(() => {
		if (session.can('settings'))
			void api
				.get<{ sources: { id: number; name: string }[] }>('/sources')
				.then((r) => (sources = r.sources.map((x) => ({ id: x.id, name: x.name }))))
				.catch(() => {});
	});
	let wide = $state(false);
	let phone = $state(false);
	let total = $state(0);
	// Live off stops the list reloading itself on news; turning it on catches up.
	let liveOn = $state(true);
	onMount(() => {
		const w = window.matchMedia('(min-width: 1024px)');
		const p = window.matchMedia('(max-width: 767px)');
		const fit = () => ((wide = w.matches), (phone = p.matches));
		fit();
		w.addEventListener('change', fit);
		p.addEventListener('change', fit);
		return () => {
			w.removeEventListener('change', fit);
			p.removeEventListener('change', fit);
		};
	});

	// The details panel is off until asked for; the choice is kept on this device. A row opens in place while it is off.
	const SIDE_KEY = 'holyarrs.history.details';
	let side = $state(false);
	onMount(() => {
		try {
			side = localStorage.getItem(SIDE_KEY) === '1';
		} catch {
			/* storage unavailable: stays off */
		}
	});
	function toggleSide() {
		side = !side;
		try {
			localStorage.setItem(SIDE_KEY, side ? '1' : '0');
		} catch {
			/* not kept */
		}
	}

	let open = $state(false);
	// The window's Show button says how many events match when nothing narrows the rows after they load.
	const counted = $derived(!keep);
</script>

<div class="toolbar topbar" data-testid="history-search-bar" use:registerPageTopbar>
	{#if dlTop.collapsed && !phone}<span class="cap"><IconButton icon="sidebar" label={t('downloads.bar.showSidebar')} onclick={() => dlTop.toggle()} data-testid="history-side-btn" /></span>{/if}
	<DlFind bind:term={() => text, typed} shown={total} {total} searchKey={phone ? '' : dlTop.searchKey} placeholder={t('downloads.hpage.searchPh')} note={total > 0 ? t(total === 1 ? 'downloads.hav.event' : 'downloads.hav.events', { n: total.toLocaleString() }) : ''} testid="history-find" />
	<span class="cap filter-btn" class:on={chips.length > 0}>
		<IconButton icon="sliders" variant="tinted" tipSide="below-end" label={chips.length ? t('downloads.hpage.filterOn', { count: chips.length }) : t('downloads.hpage.filter')} aria-haspopup="dialog" aria-expanded={open} onclick={() => (open = !open)} data-testid="history-filter" />{#if chips.length}<b class="fn" aria-hidden="true" data-testid="history-filter-count">{chips.length}</b>{/if}
	</span>
	<span class="cap live" class:off={!liveOn || live.status.state !== 'live'}>
		<IconButton icon="refresh" variant="tinted" tipSide="below-end" label={!liveOn ? t('downloads.hpage.paused') : live.status.state === 'live' ? t('downloads.hpage.liveUpdates') : t('downloads.hpage.reconnecting')} aria-pressed={liveOn} onclick={() => (liveOn = !liveOn)} data-testid="history-live" />
		<span class="dot" aria-hidden="true"></span>
	</span>
	{#if wide}
		<span class="cap side-btn" class:on={side}>
			<IconButton icon="sidebar" variant="tinted" tipSide="below-end" label={side ? t('downloads.hpage.hideDetails') : t('downloads.hpage.showDetails')} aria-pressed={side} aria-controls={wide && side ? 'history-search-details' : undefined} onclick={toggleSide} data-testid="history-details-toggle" />
		</span>
	{/if}
</div>
{#if chips.length}
	<div class="chips" data-testid="history-chips">
		{#each chips as c (c.key)}
			<button type="button" class="chip" aria-label={t('alerts.panel.remove', { text: c.label })} onclick={() => set(c.change)}>{c.label}<Icon name="x" size={12} /></button>
		{/each}
		<button type="button" class="all" onclick={clearAll}>{t('downloads.bar.clear')}</button>
	</div>
{/if}
<FilterWin bind:open {phone} {st} {members} {sources} {srcIds} {people} {me} active={chips.length} {total} {counted} {problem} {set} onclear={clearAll} />

<List {filter} {kinds} {titleById} {empty} onall={filtered ? clearAll : undefined} {wide} {phone} {side} panelId="history-search-details" {people} {me} {keep} paused={!liveOn} bind:episodeName bind:total>
	{#snippet actions(row)}<DetailActions {row} {titleById} />{/snippet}
</List>

<style>
	/* The same pinned top bar as the Library: flush at the top, sidebar-coloured, 65px row of 48px glass boxes; same glass as the app top bar. */
	.toolbar { position: sticky; top: 0; z-index: 6; display: flex; align-items: center; gap: 8px; margin: calc(-1 * var(--s-6, 24px)) calc(-1 * var(--gutter, 0px)) 16px; padding: 4px var(--gutter, 0px); min-height: 65px; box-sizing: border-box; background: var(--sidebar-bg); border-bottom: 1px solid var(--line); }
	.toolbar::before { content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none; -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); }
	:global(html:has([data-poster-wall])) .toolbar { background: color-mix(in srgb, var(--bg) 62%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); }
	.toolbar.topbar .cap { position: relative; display: flex; flex: none; align-items: center; gap: 2px; height: var(--topbar-ctl); box-sizing: border-box; padding: 3px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); -webkit-backdrop-filter: blur(18px) saturate(1.4); backdrop-filter: blur(18px) saturate(1.4); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06), 0 6px 20px -10px color-mix(in srgb, var(--shade, #000) 35%, transparent); }
	.toolbar.topbar .cap :global(.ui-ibtn) { width: var(--topbar-in); height: var(--topbar-in); border-radius: var(--r-btn); background: none; }
	.toolbar.topbar .cap :global(.ui-ibtn:hover), .toolbar.topbar .cap :global(.ui-ibtn[aria-expanded='true']) { background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text); }
	.toolbar.topbar .cap :global(.ui-ibtn[aria-pressed='true']) { background: none; }
	.side-btn :global(svg) { transform: scaleX(-1); }
	.toolbar.topbar .side-btn.on :global(.ui-ibtn) { box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--text) 35%, transparent); color: var(--text); }
	.toolbar.topbar .filter-btn.on { border-color: color-mix(in srgb, var(--text) 35%, transparent); }
	.toolbar.topbar .filter-btn.on :global(.ui-ibtn) { color: var(--text); }
	.fn { margin: 0 12px 0 2px; font: 600 14px/1 var(--font-ui); font-variant-numeric: tabular-nums; color: var(--text); }
	.live :global(.ui-ibtn) { color: var(--text); }
	.live.off :global(.ui-ibtn) { color: var(--text-muted); }
	.dot { position: absolute; top: 9px; right: 9px; width: 8px; height: 8px; border-radius: 50%; background: var(--ok); box-shadow: 0 0 0 2px var(--surface-1); pointer-events: none; }
	.live.off .dot { background: var(--text-muted); }
	.chips { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 0 0 14px; }
	.chip { display: inline-flex; align-items: center; gap: 6px; height: 30px; padding: 0 10px 0 12px; border: 1px solid var(--line); border-radius: var(--r-btn); background: var(--surface-1); color: var(--text); font: 500 12.5px/1 var(--font-ui); cursor: pointer; }
	.chip:hover { background: var(--surface-2); }
	.all { height: 30px; padding: 0 10px; border: 0; background: none; color: var(--text-muted); font: 500 12.5px/1 var(--font-ui); cursor: pointer; }
	.all:hover { color: var(--text); }
	.chip:focus-visible, .all:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .chip, .all { height: 44px; } }
	/* Phone: one row, as on the Library: search, then 36px square icons. */
	@media (max-width: 639px) {
		.toolbar { position: relative; gap: 2px; margin: 0 -8px 16px; padding: 8px; min-height: 0; }
		.toolbar :global(.dlfind) { min-width: 0; height: 44px; margin-right: 6px; }
		.toolbar :global(.dlfind .well) { height: 36px; }
		.toolbar.topbar .cap { height: auto; padding: 0; border: 0; border-radius: 0; background: none; box-shadow: none; -webkit-backdrop-filter: none; backdrop-filter: none; }
		.toolbar.topbar .cap :global(.ui-ibtn) { width: 36px; height: 36px; background: var(--surface-2); }
		.dot { top: 3px; right: 3px; box-shadow: 0 0 0 2px var(--surface-2); }
	}
</style>
