<script lang="ts">
	import { FinishSetupPill } from '#lib/setup/index.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Settings home: one card per section in a Bento grid over the blurred wall of this Library's posters, Libraries big and first, the cards arriving one after another. Each card opens its section's page (a zoom on wider screens). Phones get a plain list. Profile is the sidebar's own card.
	import Icon from '#lib/ui/Icon.svelte';
	import SettingsTile from '#lib/ui/SettingsTile.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import { entryLabel, inMaintenance, pageWords, resultKey, searchSettings, settingIndex, type SettingEntry } from './(home)/settings-search.ts';
	import GroupArt from './(home)/GroupArt.svelte';
	import { homeArt } from './(home)/art.svelte.ts';
	import { cancelOpen, push, settingsNav, zoomBack, zoomOpen, clearFlight } from './(home)/zoom.ts';
	import { partsNow, offPartName } from '#lib/mediafiles/index.ts';
	import { settingsNow, groupState, isBroken, stateWords, type GroupState } from '#lib/alerts/index.ts';
	import { page } from '$app/state';
	import { goto, preloadData } from '$app/navigation';
	import { onMount, tick } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { groupAt, groupPath, grouped, groups as allGroups, sections as all, visible } from '#lib/core/settings.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { settingsFind } from '#lib/core/settings-find.svelte.ts';

	const sections = $derived(visible(all, session.can).filter((section) => !offPartName(partsNow.answer, section.href)));
	const groups = $derived(grouped(sections).filter((g) => g.group.id !== 'profile'));
	// The drawings were made for the first five groups; the newer sections borrow the nearest one.
	const ART: Record<string, string> = { libraries: 'library', downloads: 'downloads', access: 'users', apps: 'connections', system: 'system', quality: 'quality', notifications: 'notifications' };
	// Logs live on the Status page now; searching for them still finds them there.
	const open = $derived(new Set([...sections.map((s) => s.href), ...groups.map((g) => groupPath(g.group.id)), ...(session.can('users') ? ['/settings/logs'] : [])]));
	const sectionOf = (href: string) => all.find((s) => s.href === href);
	const groupLabel = (href: string) => allGroups.find((g) => g.id === sectionOf(href)?.group)?.label ?? '';

	// Pages are results too, so "subtitles" finds the page as well as its fields.
	const index = $derived<SettingEntry[]>([...groups.map((g) => ({ label: g.group.label, href: groupPath(g.group.id), anchor: '', words: g.group.about })), ...sections.map((s) => ({ label: s.label, href: inMaintenance[s.href] ? '/settings/health' : s.href, anchor: inMaintenance[s.href] ?? '', words: `${s.about} ${pageWords[s.href] ?? ''}` })), ...settingIndex.filter((entry) => !entry.need || session.can(entry.need))]);

	// The top bar's "Search settings" (or the field below on a phone) hands over ?q= too.
	const q0 = page.url.searchParams.get('q');
	if (q0) settingsFind.term = q0;
	const query = $derived(settingsFind.term);
	const results = $derived(searchSettings(query, (h) => open.has(h), groupLabel, index).slice(0, 30));
	// Enter in the top bar field opens the first match.
	$effect(() => {
		settingsFind.first = results[0] ? link(results[0]) : '';
	});
	const answer = $derived(settingsNow.answer);

	const tone = (s: GroupState, hrefs: string[]) => (isBroken(answer, hrefs) ? 'fail' : s === 'attention' || s === 'unset' ? 'wait' : s === 'ok' ? 'ok' : '');
	// Cards that moved to their own Profile page, and Logs on Status.
	const moved: Record<string, string> = { 'twofactor-me': '/settings/account', 'sessions-me': '/settings/account', 'alerts-me': '/settings/my-alerts' };
	const link = (r: SettingEntry) => (r.href === '/settings/logs' ? to('/health') + '?tab=logs' : to(moved[r.anchor] ?? r.href) + (r.anchor ? `#${r.anchor}` : ''));

	let home = $state<HTMLElement>();
	let findEl = $state<HTMLInputElement>();

	// The top bar has no search here, so this field takes "/" from anywhere, and Enter opens the first match.
	function slash(e: KeyboardEvent) {
		if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || !findEl?.offsetParent) return;
		if ((e.target as HTMLElement | null)?.closest('input, textarea, select, [contenteditable="true"]')) return;
		e.preventDefault();
		findEl.focus();
	}
	function findKey(e: KeyboardEvent) {
		if (e.key === 'Enter') {
			e.preventDefault();
			const first = results[0];
			if (query.trim() && first) {
				settingsFind.term = '';
				void goto(link(first));
			}
		} else if (e.key === 'Escape' && settingsFind.term) {
			e.preventDefault();
			settingsFind.term = '';
		}
	}

	// The next page is fetched as soon as the pointer or focus reaches a card, so by the time the zoom lands it is ready to mount under the sheet.
	const loads = new Map<string, Promise<unknown>>();
	function warm(href: string): Promise<unknown> {
		let p = loads.get(href);
		if (!p) {
			p = preloadData(href).catch(() => null);
			loads.set(href, p);
		}
		return p;
	}

	function openGroup(e: MouseEvent, id: string, href: string) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		settingsNav.move = 'open';
		settingsNav.group = id;
		const landed = zoomOpen(e.currentTarget as HTMLElement, id);
		if (!landed) return;
		e.preventDefault();
		const ready = warm(href);
		// Load the page only once the sheet fills the screen: it mounts unseen, then the sheet clears.
		void landed.then(async (ok) => {
			if (!ok) return;
			await ready;
			await goto(href);
		});
	}

	// Escape while a card is still growing turns it back.
	function key(e: KeyboardEvent) {
		if (e.key === 'Escape' && cancelOpen()) {
			settingsNav.move = null;
			e.preventDefault();
		}
	}

	onMount(() => {
		const back = settingsNav.move === 'back' ? settingsNav.group : null;
		settingsNav.move = null;
		if (!back) {
			clearFlight();
			return;
		}
		void tick().then(() => {
			const card = home?.querySelector<HTMLElement>(`.sx-card[data-group="${back}"]`);
			// A group with no card on the home (My account) has nothing to shrink into, so drop the sheet rather than leave the page covered.
			if (!card) {
				clearFlight();
				return;
			}
			if (home && !push(home, true)) zoomBack(card, back);
			card.focus({ preventScroll: true });
		});
	});
</script>

<svelte:head><title>{t('settings.home.title')} · HolyArrs</title></svelte:head>
<svelte:window onkeydown={(e) => { key(e); slash(e); }} />

<div class="sx-home" class:searching={query.trim()} bind:this={home}>
	<div class="sx-head">
		<h1 class="sr-only">{t('settings.home.title')}</h1>
		<div class="find">
			<Icon name="search" size={17} />
			<label class="sr-only" for="settings-find">{t('settings.home.search')}</label>
			<input id="settings-find" class="input" type="search" placeholder={t('settings.home.search')} autocomplete="off" enterkeyhint="search" bind:value={settingsFind.term} bind:this={findEl} onkeydown={findKey} aria-controls={query.trim() ? 'settings-results' : undefined} data-testid="search-box" />
		</div>
		<FinishSetupPill />
	</div>

	{#if query.trim()}
		{#if results.length}
			<ul class="results" id="settings-results" aria-label={t('settings.home.matching')} data-testid="setting-results">
				{#each results as r (resultKey(r))}
					{@const s = sectionOf(r.href)}
					<li>
						<a class="row-link" href={link(r)} data-testid="setting-result" onclick={() => (settingsFind.term = '')}>
							<SettingsTile icon={s?.icon ?? 'settings'} tint={s?.tint ?? 'gray'} />
							<span class="setting-copy">
								<strong>{entryLabel(r)}</strong>
								<span>{r.href === '/settings/logs' ? t('settings.home.statusLogs') : r.anchor ? `${groupLabel(r.href)} › ${s?.label ?? ''}${r.advanced ? ' › ' + t('settings.home.advanced') : ''}` : (groupAt(r.href)?.line ?? t('settings.home.page', { group: groupLabel(r.href) }))}</span>
							</span>
							<Icon name="chevronRight" size={16} />
						</a>
					</li>
				{/each}
			</ul>
		{:else}
			<EmptyState compact icon="search" title={t('settings.home.noMatch')} text={t('settings.home.noMatchText')} action={{ label: t('settings.home.clear'), onclick: () => (settingsFind.term = '') }} />
		{/if}
	{:else}
		<!-- Problems show in the alerts panel and as the group's chip on its card, not as a banner here. -->
		<div class="bento" data-count={groups.length}>
			{#each groups as { group, items }, i (group.id)}
				{@const gs = answer ? groupState(answer, items.map((i) => i.href)) : null}
				{@const href = to(groupPath(group.id))}
				<a class="sx-card" {href} data-group={group.id} data-testid="settings-group" style="--i: {i}" aria-describedby="line-{group.id}" onclick={(e) => openGroup(e, group.id, href)} onpointerenter={() => warm(href)} onpointerdown={() => warm(href)} onfocus={() => warm(href)}>
					<span class="sx-face">
						<span class="lift" aria-hidden="true"></span>
						<span class="words">
							<h2 class="nm">{group.label}</h2>
							<span class="pp" id="line-{group.id}">{group.line}</span>
						</span>
						{#if gs && (gs.state === 'attention' || gs.state === 'unset') && stateWords(gs)}<span class="chip {tone(gs.state, items.map((i) => i.href))}" data-testid="group-status">{stateWords(gs)}</span>{/if}
						{#if ART[group.id]}<span class="art-hold"><GroupArt group={ART[group.id]} posters={homeArt.posters} /></span>{:else}<span class="art-icon" aria-hidden="true"><Icon name={group.icon} size={56} stroke={1.4} /></span>{/if}
					</span>
				</a>
			{/each}
		</div>
		<ul class="phone-list card" data-testid="settings-list">
			{#each groups as { group, items } (group.id)}
				{@const gs = answer ? groupState(answer, items.map((i) => i.href)) : null}
				<li>
					<a href={to(groupPath(group.id))} data-testid="settings-list-item">
						<Icon name={group.icon} size={20} />
						<span class="li-txt"><strong>{group.label}</strong><span>{group.line}</span></span>
						{#if gs && (gs.state === 'attention' || gs.state === 'unset') && stateWords(gs)}<span class="chip {tone(gs.state, items.map((i) => i.href))}">{stateWords(gs)}</span>{/if}
						<Icon name="chevronRight" size={16} />
					</a>
				</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	/* Desktop: a compact landing, at most 640px tall and 1180px wide, centred. On short windows it shrinks to fit (main's 24px top and 64px bottom padding taken out), so it never scrolls. */
	/* Desktop: the grid sits in the middle of the window, across and down, and grows with it (no scroll). */
	.sx-home { display: flex; flex-direction: column; justify-content: safe center; width: 100%; max-width: min(1480px, calc((100dvh - var(--topbar) - 88px) * 1.9)); margin-inline: auto; margin-bottom: -40px; height: calc(100dvh - var(--topbar) - 48px); min-height: 420px; }
	/* While searching, the box stays at the top whether there are many results, few or none. */
	.sx-home.searching { justify-content: flex-start; }
	.lede { margin: -14px 0 22px; color: var(--text-muted); font: var(--t-body); }
	/* The top bar hides its search on this page; the field lives here on every width, with Finish setup as a pill at the row's end. */
	.sx-head { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin: 0 0 18px; }
	.find { position: relative; flex: 1 1 240px; min-width: 0; display: flex; align-items: center; }
	.find > :global(.icon) { position: absolute; inset-inline-start: 14px; color: var(--text-muted); pointer-events: none; }
	.find .input { width: 100%; height: 44px; min-height: 44px; padding-inline-start: 40px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--surface-2) 80%, transparent); border-color: transparent; font: var(--t-body); }

	.fix { display: inline-flex; align-items: center; gap: 2px; min-height: 44px; padding: 0 6px 0 12px; color: var(--accent-text); font: var(--t-callout); font-weight: 600; }

	/* Bento: Libraries tall on the left, the other sections around it. */
	.bento { flex: 0 1 auto; height: min(820px, 100%); display: grid; grid-template-columns: 1.35fr repeat(3, 1fr); grid-template-rows: minmax(150px, 1fr) minmax(150px, 1fr); gap: 14px; min-height: 0; }
	/* The cards arrive one after another: Libraries first and furthest, the rest as a wave with shrinking gaps. */
	.sx-card { animation: sx-in 620ms cubic-bezier(0.22, 1, 0.36, 1) backwards; animation-delay: calc(60ms + var(--i, 0) * 55ms - var(--i, 0) * var(--i, 0) * 2.5ms); }
	.sx-card:first-child { animation-name: sx-lead; animation-duration: 760ms; }
	@keyframes sx-in { from { opacity: 0; transform: translateY(14px) scale(0.985); } }
	@keyframes sx-lead { from { opacity: 0; transform: translateY(26px) scale(0.97); } }
	.art-icon { position: absolute; right: 22px; bottom: 18px; color: color-mix(in srgb, var(--text) 22%, transparent); }
	.phone-list { display: none; margin: 0; padding: 4px 0 !important; list-style: none; }
	.phone-list li + li { box-shadow: inset 0 1px 0 var(--line); }
	.phone-list a { display: flex; align-items: center; gap: 14px; min-height: 60px; padding: 10px 14px; color: var(--text); text-decoration: none; }
	.phone-list a > :global(.icon:first-child) { color: var(--accent-text); flex: none; }
	.phone-list a > :global(.icon:last-child) { color: var(--text-muted); flex: none; }
	.li-txt { display: block; min-width: 0; flex: 1; }
	.li-txt strong { display: block; font: 600 16px/1.3 var(--font-ui); }
	.li-txt span { display: block; margin-top: 2px; color: var(--text-muted); font: 400 13px/1.35 var(--font-ui); }
	.phone-list .chip { position: static; flex: none; }
	.sx-card { position: relative; display: block; min-width: 0; container-type: inline-size; border-radius: var(--r-panel); color: var(--text); text-decoration: none; -webkit-tap-highlight-color: transparent; }
	.sx-card[data-group='libraries'] { grid-row: span 2; }
	.sx-card:focus-visible { outline: none; }
	.sx-card:focus-visible .sx-face { box-shadow: var(--focus-ring), 0 1px 2px color-mix(in srgb, var(--shade, #000) 12%, transparent); }
	/* The link box never moves (so the pointer never slips off its edge and the hover never flickers); the face inside it lifts. */
	.sx-face {
		position: absolute; inset: 0; display: block; overflow: hidden; padding: 24px; border-radius: inherit;
		/* Status-plate glass: see-through, frosted, with a lit top edge. */
		background: color-mix(in srgb, var(--surface-1) 52%, transparent);
		-webkit-backdrop-filter: blur(28px) saturate(1.6); backdrop-filter: blur(28px) saturate(1.6);
		box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.18), 0 0 0 1px color-mix(in srgb, var(--text) 12%, transparent), 0 20px 50px -30px color-mix(in srgb, var(--shade, #000) 50%, transparent);
		transition: transform var(--dur-slow) var(--ease-out);
		will-change: transform;
	}
	/* Nothing drawn behind the cards: the blur would show nothing, and without a graphics card it slows the page down. */
	:global(html:not([data-pattern]):not(:has([data-poster-wall], [data-testid='theme-backdrop'], [data-testid='theme-particles'], [data-testid='own-particles']))) .sx-face { -webkit-backdrop-filter: none; backdrop-filter: none; }
	/* The deeper shadow is its own layer that fades in: no shadow repaint on hover. */
	.lift { position: absolute; inset: 0; border-radius: inherit; box-shadow: 0 2px 4px color-mix(in srgb, var(--shade, #000) 10%, transparent), 0 14px 32px color-mix(in srgb, var(--shade, #000) 20%, transparent); opacity: 0; transition: opacity var(--dur-slow) var(--ease-out); pointer-events: none; }
	.words { position: relative; z-index: 2; display: block; }
	.nm { font: 700 22px/1.2 var(--font-display, var(--font-ui)); letter-spacing: -0.018em; }
	.pp { display: block; margin-top: 4px; color: var(--text-muted); font: var(--t-subhead); }
	.sx-card[data-group='libraries'] .nm { font-size: 30px; letter-spacing: -0.022em; }
	.chip { position: absolute; z-index: 2; top: 20px; right: 20px; }
	/* Every width: words first, the drawing fills what is left under them, so text never sits on the animation.
	   The title shrinks with the card; one that is still too long takes a second line. */
	.sx-face { display: flex; flex-direction: column; }
	.art-hold { position: relative; flex: 1 1 0; min-height: 0; margin: 10px -24px -24px; }
	.art-hold :global(.sx-art) { top: 0; }
	.nm { overflow-wrap: anywhere; font-size: clamp(13px, 8.8cqi, 22px); }
	.sx-card[data-group='libraries'] .nm { font-size: clamp(18px, 9cqi, 30px); }
	.chip { position: static; align-self: flex-start; margin-top: 8px; }
	.art-hold :global(.sx-art) { transition: transform 700ms var(--ease-out); }
	@media (hover: hover) {
		.sx-card:hover .sx-face { transform: translateY(-3px); }
		.sx-card:hover .lift { opacity: 1; }
		.sx-card:hover .art-hold :global(.sx-art) { transform: scale(1.025); }
	}
	.sx-card:active .sx-face { transform: scale(0.985); transition-duration: var(--dur-instant); }

	/* Tablet: Library across the top, two by two under it. */
	@media (min-width: 768px) and (max-width: 1100px) {
		.sx-home { height: auto; }
		.bento { grid-template-columns: 1fr 1fr; grid-template-rows: 260px; grid-auto-rows: 220px; min-height: 0; flex: none; height: auto; }
		.sx-card[data-group='libraries'] { grid-row: auto; grid-column: span 2; }
	}
	/* Phone: two columns, Library wide on top. */
	@media (max-width: 767px) {
		.sx-home { min-height: 0; height: auto; }
		.lede { margin: -10px 0 16px; }
		/* Phones: a plain list of the sections instead of the cards. */
		.bento { display: none !important; }
		.phone-list { display: block; }
		.bento { grid-template-columns: 1fr 1fr; grid-template-rows: 210px; grid-auto-rows: 168px; gap: 12px; min-height: 0; flex: none; height: auto; }
		.sx-card[data-group='library'] { grid-row: auto; grid-column: span 2; }
		/* Words first, the drawing after them: a long line (Finnish, Hungarian) pushes the drawing down instead of running under it. */
		.sx-face { display: flex; flex-direction: column; padding: 16px; }
		.art-hold { position: relative; flex: 1 1 0; min-height: 0; margin: 6px -16px -16px; }
		.art-hold :global(.sx-art) { top: 0; }
		.nm { font-size: 19px; }
		.sx-card[data-group='library'] .nm { font-size: 24px; }
		.pp { font-size: 13px; }
		.chip { position: static; align-self: flex-start; margin-top: 6px; }
	}
	/* Four groups (a part turned off or not allowed): the last card takes the row, so no cell sits empty. */
	.bento[data-count='4'] .sx-card:last-child { grid-column: span 2; }

	@media (prefers-reduced-motion: reduce) {
		.sx-card { animation: none; }
		.sx-face, .lift, .art-hold :global(.sx-art) { transition: none; }
		.sx-card:hover .sx-face, .sx-card:active .sx-face { transform: none; }
		.sx-card:hover .art-hold :global(.sx-art) { transform: none; }
	}

	/* Search results. */
	.results { margin: 0; border-radius: var(--r-panel); background: color-mix(in srgb, var(--surface-1) 90%, transparent); box-shadow: 0 0 0 1px var(--line); padding: 6px; }
	.results li + li { border-top: 1px solid var(--line); }
	.row-link { display: flex; align-items: center; gap: 12px; min-height: 56px; padding: 8px 12px; border-radius: var(--r-btn); transition: background var(--dur-fast) var(--ease-out); }
	.row-link:hover { background: var(--surface-2); }
	.setting-copy { display: block; min-width: 0; flex: 1; }
	.setting-copy strong, .setting-copy span { display: block; }
	.setting-copy strong { font: var(--t-headline); font-size: 15px; }
	.setting-copy span { margin-top: 2px; color: var(--text-muted); font: var(--t-subhead); font-weight: 400; }
	.row-link > :global(.icon:last-child) { flex: none; color: var(--text-muted); }

	/* The zoom's moving pieces live on the page body (zoom.ts). */
	:global(.sx-ghost), :global(.sx-flyart) { position: fixed; z-index: 25; pointer-events: none; transform-origin: 0 0; will-change: transform, opacity; }
	:global(.sx-ghost) { border-radius: 0; background: linear-gradient(color-mix(in srgb, var(--surface-1) 80%, transparent), color-mix(in srgb, var(--surface-1) 80%, transparent)), var(--bg); backface-visibility: hidden; contain: strict; box-shadow: 0 0 0 1px var(--line), 0 12px 28px color-mix(in srgb, var(--shade, #000) 18%, transparent); }
	:global(.sx-flyart) { overflow: hidden; border-radius: var(--r-panel); }
</style>
