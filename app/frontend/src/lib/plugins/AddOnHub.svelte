<!-- The Languages and Indexers tabs, built like Plugins and Themes: the top bar's search, refresh and filter menu (sort, show), chips, and every item as a row that opens its own window. -->
<script lang="ts" generics="T extends HubItem">
	import { onMount, tick, type Snippet } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { barLead, barTools, pluginScope } from '#lib/core/search-field.svelte.ts';
	import { DlFind } from '#lib/downloads/index.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import NoMatchRow from './NoMatchRow.svelte';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import type { HubItem } from './hub-items.ts';
	import { fitRow } from './fit-row.ts';
	import { switchTheme, theme } from '#lib/accounts/index.ts';
	import './seg.css';
	import ScrollRow from './ScrollRow.svelte';
	import FilterPills from './FilterPills.svelte';

	let {
		items,
		chips,
		fits,
		match,
		firstSort,
		groupLabel,
		factLabel,
		search,
		rowid,
		testid,
		onrefresh,
		offline = false,
		add,
		action,
		art,
		list,
		sortBy = $bindable('first'),
		presorted = false,
		showMenu = true,
		drops,
		dropFits,
		fields,
		dropsAfter,
		details = true
	}: {
		/** Extra controls drawn at the end of the drops row. */
		dropsAfter?: Snippet;
		/** False: items open no details window; only their button acts. */
		details?: boolean;
		/** Draw the dropdowns as one full-width row of labelled fields, with a count line, and always show the page's own list (as the indexers website does). */
		fields?: { count: (shown: number, total: number) => string };
		/** Labelled dropdowns shown instead of the chips; each starts at 'all'. `seg` draws it as a row of buttons; `pill` as the compact open-pill track (all drops must set it). */
		drops?: { id: string; label: string; seg?: boolean; pill?: boolean; few?: number; icon?: IconName; options: { id: string; label: string; icon?: IconName; flag?: string; path?: string; sq?: string; n?: number }[] }[];
		dropFits?: (item: T, picked: Record<string, string>) => boolean;
		/** The Sort menu's pick: 'first', 'name', or anything else when the page sorts some other way. */
		sortBy?: string;
		/** The items already come in the order to show; the hub never reorders them. */
		presorted?: boolean;
		/** Whether the filter menu has its Show (All / Installed) part. */
		showMenu?: boolean;
		/** Picture for the icon square instead of the letters (inner SVG, viewBox 0 0 30 20). */
		art?: (key: string) => string;
		/** The page's own list view. */
		list?: Snippet<[T[], (i: T) => void, string]>;
		/** In their first order; Sort by Name reorders them. */
		items: T[];
		chips: { id: string; label: string }[];
		fits: (item: T, chip: string) => boolean;
		match: (item: T, term: string) => boolean;
		/** What the first order is called in the Sort menu; without it the menu has no Sort part (the page's list sorts itself). */
		firstSort?: string;
		groupLabel: string;
		factLabel: string;
		search: string;
		rowid: string;
		testid: string;
		onrefresh: () => Promise<void>;
		/** Offline mode is on: Refresh is turned off with the note. */
		offline?: boolean;
		/** The + button, when there is something to add by hand. */
		add?: { label: string; href?: string; onclick?: () => void };
		/** The main button of one item; big in its window. */
		action: Snippet<[T]>;
	} = $props();

	// Light / dark / auto, the same button as on Plugins and Themes, so all four tabs share one top bar.
	const MODES = [{ v: 'light', icon: 'sun', label: 'accounts.theme.hub.modeLight' }, { v: 'dark', icon: 'moon', label: 'accounts.theme.hub.modeDark' }, { v: 'system', icon: 'contrast', label: 'accounts.theme.hub.modeAuto' }] as const;
	const modeNow = $derived(MODES.find((m) => m.v === theme.choice) ?? MODES[2]);
	function nextMode() {
		const i = MODES.findIndex((m) => m.v === theme.choice);
		switchTheme({ mode: MODES[(i + 1) % MODES.length].v });
	}
	let showOnly = $state<'all' | 'installed'>('all');
	let chip = $state('all');
	let picked = $state<Record<string, string>>({});
	let vw = $state(typeof window === 'undefined' ? 1200 : window.innerWidth);
	let width = $state(1200);
	const phone = $derived(width < 640);
	let refreshing = $state(false);
	let open = $state(false);
	let openKey = $state('');
	const sel = $derived(items.find((i) => i.key === openKey));
	const shown = $derived.by(() => {
		const out = items.filter((i) => (chip === 'all' || fits(i, chip)) && (!dropFits || dropFits(i, picked)) && (showOnly === 'all' || i.installed) && match(i, pluginScope.term.trim()));
		return sortBy === 'name' && !presorted ? out.sort((a, b) => a.name.localeCompare(b.name)) : out;
	});

	const filterItems = $derived<MenuItem[]>([
		...(firstSort
			? ([
					{ kind: 'heading', label: t('plugins.sortBy') },
					{ label: firstSort, checked: sortBy === 'first', onselect: () => (sortBy = 'first') },
					{ label: t('plugins.sortName'), checked: sortBy === 'name', onselect: () => (sortBy = 'name') }
				] satisfies MenuItem[])
			: []),
		...(showMenu
			? ([
					...(firstSort ? ([{ kind: 'separator' }] satisfies MenuItem[]) : []),
					{ kind: 'heading', label: t('plugins.show') },
					{ label: t('plugins.showAll'), checked: showOnly === 'all', onselect: () => (showOnly = 'all') },
					{ label: t('plugins.showInstalled'), checked: showOnly === 'installed', onselect: () => (showOnly = 'installed') }
				] satisfies MenuItem[])
			: [])
	]);

	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		try {
			await onrefresh();
		} finally {
			refreshing = false;
		}
	}
	function show(i: T) {
		if (!details) return;
		openKey = i.key;
		open = true;
	}
	async function closed() {
		await tick();
		document.querySelector<HTMLElement>(`[data-testid="${rowid}"][data-id="${CSS.escape(openKey)}"] .open`)?.focus();
	}

	onMount(() => {
		// The top-bar box searches this tab.
		pluginScope.on = true;
		pluginScope.term = '';
		return () => {
			barTools.snippet = null;
			barLead.snippet = null;
			pluginScope.on = false;
			pluginScope.term = '';
			pluginScope.placeholder = '';
		};
	});
	$effect(() => {
		pluginScope.placeholder = search;
	});
	$effect(() => {
		barTools.snippet = vw >= 768 ? tools : null;
		barLead.snippet = vw >= 768 && add ? addBtn : null;
	});
</script>

<svelte:window bind:innerWidth={vw} />

{#snippet addBtn()}
	{#if add}<span class="cap" data-testid="{testid}-add"><IconButton icon="plus" label={add.label} href={add.href} onclick={add.onclick} /></span>{/if}
{/snippet}

{#snippet tools()}
	<span class="cap" data-testid="{testid}-refresh"><IconButton icon="refresh" label={offline ? `${t('plugins.refreshList')}: ${t('plugins.offline')}` : t('plugins.refreshList')} class="hrefresh" disabled={refreshing || offline} aria-busy={refreshing || undefined} onclick={refresh} /></span>
	{#if filterItems.length}<span class="cap" data-testid="{testid}-filter"><Menu label={t('plugins.filter')} variant="icon" icon="sliders" items={filterItems} width={220} align="end" /></span>{/if}
	<span class="cap" data-testid="{testid}-mode"><IconButton icon={modeNow.icon} label={t(modeNow.label)} onclick={nextMode} /></span>
{/snippet}

{#snippet mark(i: T, size: number)}<span class="pic" aria-hidden="true" style:--pic="{size}px">{#if art}<svg class="art" viewBox="0 0 30 20">{@html art(i.key)}</svg>{:else}{i.mark}{/if}</span>{/snippet}
{#snippet own(i: T)}<span lang={i.lang}>{i.name}</span>{/snippet}

<div class="settings-content hub" bind:clientWidth={width} data-testid={testid}>
	<div class="ptools" class:phone role="toolbar" aria-label={t('plugins.filter')}>
		<DlFind bind:term={pluginScope.term} shown={shown.length} total={items.length} searchKey="" placeholder={search} testid="{testid}-find" />
		{#if vw < 768}{@render addBtn()}{@render tools()}{/if}
	</div>
	{#if fields && drops && !drops.some((d) => d.seg || d.pill)}
		<div class="fields" role="search" data-testid="{testid}-drops">
			{#each drops as d (d.id)}
				<label class="field"><span class="dlabel">{d.label}</span><span class="pick"><select value={picked[d.id] ?? 'all'} onchange={(e) => (picked = { ...picked, [d.id]: e.currentTarget.value })}>{#each [{ id: 'all', label: t('plugins.tabAll') }, ...d.options] as o (o.id)}<option value={o.id}>{o.label}</option>{/each}</select></span></label>
			{/each}
		</div>
		<p class="fcount" aria-live="polite" data-testid="{testid}-count">{fields.count(shown.length, items.length)}</p>
	{:else if drops?.some((d) => d.pill)}
		<FilterPills fields={drops} bind:picked {testid} />
		{#if fields}<p class="fcount" aria-live="polite" data-testid="{testid}-count">{fields.count(shown.length, items.length)}</p>{/if}
	{:else if drops}
		<div class="drops" use:fitRow data-testid="{testid}-drops">
			{#each drops as d (d.id)}
				{@const now = picked[d.id] ?? 'all'}
				{#if d.seg}
					{@const opts = [{ id: 'all', label: t('plugins.tabAll') } as (typeof d.options)[number], ...d.options]}
					<span class="drop seg-drop"><span class="dlabel" aria-hidden="true">{d.label}</span><span class="seg addon-seg" role="group" aria-label={d.label}>{#each opts as o (o.id)}<button type="button" class:on={now === o.id} class:ic={o.icon || o.flag || o.path || o.sq} title={o.label} aria-label={o.label} aria-pressed={now === o.id} onclick={() => (picked = { ...picked, [d.id]: o.id })}>{#if o.icon}<Icon name={o.icon} size={15} />{:else if o.flag}<svg class="sflag" viewBox="0 0 30 20" aria-hidden="true">{@html o.flag}</svg>{:else if o.path}<svg class="spath" viewBox="0 0 24 24" aria-hidden="true">{@html o.path}</svg>{:else if o.sq}<span class="ssq {o.sq}" aria-hidden="true"></span>{/if}<span class="slabel">{o.label}</span></button>{/each}</span><span class="pick seg-pick"><select aria-label={d.label} value={now} onchange={(e) => (picked = { ...picked, [d.id]: e.currentTarget.value })}>{#each [{ id: 'all', label: t('plugins.tabAll') }, ...d.options] as o (o.id)}<option value={o.id}>{o.label}</option>{/each}</select></span></span>
				{:else}
				<span class="drop"><span class="dlabel" aria-hidden="true">{d.label}</span><Menu label={d.label} variant="button" align="start" width={200} text={[{ id: 'all', label: t('plugins.tabAll') }, ...d.options].find((o) => o.id === now)?.label} items={[{ id: 'all', label: t('plugins.tabAll') }, ...d.options].map((o) => ({ label: o.label, checked: now === o.id, onselect: () => (picked = { ...picked, [d.id]: o.id }) }))} /></span>
				{/if}
			{/each}
			{@render dropsAfter?.()}
		</div>
		{#if fields}<p class="fcount" aria-live="polite" data-testid="{testid}-count">{fields.count(shown.length, items.length)}</p>{/if}
	{:else if chips.length}
		<ScrollRow class="tabs" label={t('plugins.filter')} testid="{testid}-tabs">
			<Chip label={t('plugins.tabAll')} selected={chip === 'all'} onclick={() => (chip = 'all')} />
			{#each chips as c (c.id)}<Chip label={c.label} selected={chip === c.id} onclick={() => (chip = c.id)} />{/each}
		</ScrollRow>
	{/if}
	<div class="plist">
		{#if list}{@render list(shown, show, sortBy)}{/if}
		{#if !shown.length}<NoMatchRow q={pluginScope.term} onclear={() => ((pluginScope.term = ''), (chip = 'all'), (picked = {}), (showOnly = 'all'))} />{/if}
	</div>
</div>

<Sheet bind:open size="sm" title={sel?.name ?? ''} hideTitle onclose={closed}>
	{#if sel}
		<div class="win" data-testid="{testid}-detail" data-id={sel.key}>
			{@render mark(sel, 64)}
			<div class="who"><h2 dir="auto">{@render own(sel)}</h2><p class="small muted">{sel.about}</p>{#if sel.note}<p class="small">{sel.note}</p>{/if}</div>
			<dl>
				{#if sel.group}<div><dt>{groupLabel}</dt><dd>{sel.group}</dd></div>{/if}
				{#if sel.fact}<div><dt>{factLabel}</dt><dd>{sel.fact}</dd></div>{/if}
			</dl>
			<div class="wact">{@render action(sel)}</div>
		</div>
	{/if}
</Sheet>

<style>
	/* The same sizes as Plugins and Themes (routes/add-ons/+page.svelte, ThemeHub.svelte). */
	.hub { container-type: inline-size; }
	.ptools { position: relative; z-index: 2; grid-column: 1 / -1; display: flex; flex-wrap: nowrap; align-items: center; gap: 8px; }
	.ptools :global(.dlfind) { flex: 1 1 260px; min-width: 0; }
	/* On a phone the search and its buttons share one row. */
	.ptools.phone { gap: 4px; }
	.ptools.phone :global(.dlfind) { flex: 1 1 0; min-width: 0; }
	.ptools.phone .cap { height: 52px; padding: 3px 0; }
	.ptools.phone .cap :global(.ui-ibtn), .ptools.phone .cap :global(.trigger) { width: 38px; }
	.ptools.phone :global(.kb), .ptools.phone :global(.note) { display: none; }
	/* While typing, the tools step aside so the words have the whole row. */
	.ptools.phone:has(:global(.dlfind:focus-within)) .cap { display: none; }
	@media (min-width: 768px) { .ptools { display: none; } }
	.cap { display: flex; flex: none; align-items: center; height: 52px; box-sizing: border-box; padding: 3px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06), 0 6px 20px -10px rgb(0 0 0 / 0.35); }
	.cap :global(.ui-ibtn), .cap :global(.trigger) { width: 44px; height: 44px; border-radius: var(--r-btn); }
	:global(:is(.btools, .blead)) .cap { height: 44px; padding: 0; border: 1px solid transparent; border-radius: var(--r-pill); background: color-mix(in srgb, var(--surface-2) 70%, transparent); -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); box-shadow: 0 8px 24px rgb(0 0 0 / 0.18), 0 0 0 0.5px color-mix(in srgb, var(--text) 14%, transparent); }
	:global(:is(.btools, .blead)) .cap :global(.ui-ibtn), :global(:is(.btools, .blead)) .cap :global(.trigger) { border-radius: var(--r-pill); }
	:global(.ui-srow.tabs) { grid-column: 1 / -1; margin-block: calc(var(--s-1) * -1); }
	.drops { grid-column: 1 / -1; display: flex; flex-wrap: wrap; gap: var(--s-2) var(--s-3); }
	.drop { display: grid; gap: 4px; min-width: 0; }
	.dlabel { color: var(--text-muted); font: 600 11px/1.2 var(--font-ui); letter-spacing: 0.06em; text-transform: uppercase; }
	.seg :global(svg) { flex: none; }
	.sflag { width: 18px; height: 12px; border-radius: 2px; }
	.spath { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
	.ssq { width: 10px; height: 10px; border-radius: 2px; background: #b7b0a2; }
	.ssq.up { background: #2fbf71; } .ssq.limited { background: #e0a91b; } .ssq.down { background: var(--red, #d22f25); }
	/* Step 2: options that have a picture show only it; the name stays as title and aria-label. */
	.drops:global([data-fit='2']) .seg button.ic .slabel { display: none; }
	.drops:global([data-fit='2']) .seg button.ic { padding: 0 8px; }
	.drops:global([data-wrap]):has(.seg-drop) { flex-wrap: wrap; }
	/* Filter groups always share one row; they compact in steps as the hub narrows. */
	.drops:has(.seg-drop) { flex-wrap: nowrap; min-width: 0; }
	.drops:has(.seg-drop) > :global(*) { flex: none; }
	.pick.seg-pick { display: none; }
	.drops:is(:global([data-fit='1'], [data-fit='2'])):has(.seg-drop) { gap: var(--s-2); }
	.drops:is(:global([data-fit='1'], [data-fit='2'])) .seg button { padding: 0 7px; font-size: 12px; }
	.drops:global([data-fit='3']) .seg-drop > .seg { display: none; }
	.drops:global([data-fit='3']) .pick.seg-pick { display: block; }
	.drops:global([data-fit='3']):has(.seg-drop) { display: grid; grid-template-columns: none; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: var(--s-2); }
	.seg-pick select { width: 100%; height: 36px; padding: 0 26px 0 10px; border: 0; border-radius: var(--r-btn); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); color: var(--text); font: inherit; font-size: 13px; text-overflow: ellipsis; appearance: none; cursor: pointer; }
	.seg-pick select:focus-visible { outline: none; box-shadow: 0 0 0 1.5px var(--text-muted); }
	@container (max-width: 480px) { .drops:not(:has(.seg-drop)) { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--s-2); } .drop :global(.trigger) { width: 100%; justify-content: space-between; } }
	/* The indexers website's filter row: equal-height bordered fields, one row as wide as the table, two columns on a phone. */
	.fields { grid-column: 1 / -1; display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: var(--s-3); align-items: end; }
	.field { display: grid; gap: 6px; min-width: 0; margin: 0; }
	.field select { margin: 0; min-height: 0; }
	.field select { box-sizing: border-box; width: 100%; height: 44px; padding: 0 12px; border: 1px solid var(--line-strong, var(--line)); border-radius: var(--r-btn); background: var(--surface-1); color: var(--text); font: inherit; font-size: 14px; }
	.field select { appearance: none; padding-right: 34px; cursor: pointer; text-overflow: ellipsis; }
	.pick { position: relative; display: block; }
	.pick::after { content: ''; position: absolute; top: 50%; right: 15px; width: 7px; height: 7px; border: solid var(--text-muted); border-width: 0 1.5px 1.5px 0; transform: translateY(-70%) rotate(45deg); pointer-events: none; }
	.field select option { background: var(--surface-1); color: var(--text); }
	.field select:hover { border-color: var(--text-muted); }
	.field select:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 1px; }
	.fcount { grid-column: 1 / -1; margin: calc(var(--s-1) * -1) 0 0; color: var(--text-muted); font-size: 14px; }
	@container (max-width: 760px) { .fields { grid-template-columns: 1fr 1fr; } }
	.plist { grid-column: 1 / -1; container-type: inline-size; }
	.pic { flex: none; display: grid; place-items: center; width: var(--pic); height: var(--pic); border-radius: calc(var(--pic) * 0.23); background: var(--surface-2); color: var(--text-muted); font-size: calc(var(--pic) * 0.34); font-weight: 600; letter-spacing: normal; }
	.art { width: 72%; aspect-ratio: 3 / 2; border-radius: 3px; }
	.chips { display: flex; gap: 4px; min-width: 0; overflow: hidden; }
	/* The main button, as on Plugins and Themes; the pages' buttons carry these classes. */
	.hub :global(.get), .win :global(.get) { display: inline-flex; align-items: center; justify-content: center; gap: 5px; height: 32px; padding: 0 14px; border: 0; border-radius: var(--r-pill); background: var(--surface-1); color: var(--text); box-shadow: 0 0 0 1px var(--line-strong); font: inherit; font-size: 13px; font-weight: 600; text-decoration: none; white-space: nowrap; cursor: pointer; }
	.win :global(.get) { height: 44px; padding: 0 var(--s-5, 20px); }
	.hub :global(.get:hover), .win :global(.get:hover) { filter: brightness(1.08); }
	.hub :global(.get:focus-visible), .win :global(.get:focus-visible) { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.hub :global(.get[aria-disabled='true']), .win :global(.get[aria-disabled='true']) { opacity: 0.6; cursor: default; }
	.hub :global(.get.step), .win :global(.get.step) { background: transparent; color: var(--ok-text, var(--text)); box-shadow: inset 0 0 0 1px var(--line); }
	@media (max-width: 767px), (pointer: coarse) { .hub :global(.get), .hub :global(.abox) { height: 44px; } }
	.hub :global(.spin), .win :global(.spin) { width: 12px; height: 12px; border-radius: 50%; border: 2px solid currentColor; border-right-color: transparent; animation: hspin 0.8s linear infinite; }
	:global(.hrefresh[aria-busy='true'] svg) { animation: hspin 0.9s linear infinite; }
	@keyframes hspin { to { transform: rotate(1turn); } }
	@media (prefers-reduced-motion: reduce) { .hub :global(.spin), .win :global(.spin), :global(.hrefresh[aria-busy='true'] svg) { animation: none; } }
	.win { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--s-4); align-items: center; }
	.who h2 { margin: 0; font-size: 22px; font-weight: 650; letter-spacing: normal; overflow-wrap: anywhere; }
	.who p { margin: 4px 0 0; }
	dl { grid-column: 1 / -1; display: grid; gap: 8px; margin: 0; }
	dl div { display: flex; justify-content: space-between; gap: var(--s-4); }
	dt { color: var(--text-muted); }
	dd { margin: 0; text-align: right; }
	.wact { grid-column: 1 / -1; display: flex; justify-content: flex-end; }
</style>
