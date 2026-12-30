<script lang="ts">
	// One plugin's details: logo, name, developers, actions, what it does, how it works, what it can reach, what's new and facts.
	// One dialog (P6b): a header band with logo, name, developers and buttons, then detail chips, About and Can access; it fits 1366 x 768 without scrolling.
	import type { Snippet } from 'svelte';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import { bytes, date } from '#lib/core/format.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Badge from '#lib/ui/Badge.svelte';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import PluginPagesLinks from './PluginPagesLinks.svelte';
	import PluginActivity from './PluginActivity.svelte';
	import { scopeWarnings, resourcesLine, scopeLines, abilities, categoryLabel, categoryOf, developers, pluginAbout, pluginState, offReason, safeLink, versionLink, noLockNotice, shownName, shownVersion, freshUpdate, shortCount, shortDate, pluginIcon, devPicture, devLink, isProject, brokenPics as broken, showsSigned, foldersMissing } from './view.ts';
	import Avatar from '#lib/ui/Avatar.svelte';
	import ClampText from './ClampText.svelte';
	import type { Plugin, PluginOverview } from './types.ts';

	let { p, badge = '', noLockTag = false, noCaps = false, noLockReason, actions, extra, onclose }: { p: Plugin; badge?: string; noLockTag?: boolean; /** This system can't apply the memory, process and CPU caps. */ noCaps?: boolean; noLockReason?: PluginOverview['file_lock_reason']; actions: Snippet; extra?: Snippet; onclose: () => void; } = $props();

	// Where the plugin file lock is explained.
	const NO_LOCK_DOCS = 'https://docs.holyarrs.com/run/platforms/#plugin-file-lock';
	const name = $derived(shownName(p));
	const devs = $derived(developers(p));
	const can = $derived(abilities(p));
	// Each permission once, in plain words, never what Can access already says, and no raw ids.
	const details = $derived([...new Set(scopeLines(p.scope_groups).map((x) => x.line))].filter((l) => !can.includes(l)));
	const repo = $derived(safeLink(p.repo));
	const shortRepo = $derived(repo ? repo.replace(/^https:\/\/(www\.)?(github\.com\/)?/, '') : '');
	// The Source chip shows only the repo's own name (owner/name in its tooltip).
	const repoName = $derived(shortRepo.replace(/\/$/, '').split('/').pop() ?? '');
	const onGithub = $derived(/^https:\/\/(www\.)?github\.com\//.test(repo));
	// The dialog's About: the long description and the steps as one short block.
	const aboutParas = $derived([...(p.long_description || pluginAbout(p)).split(/\n+/).filter(Boolean), ...(p.how_it_works?.length ? [p.how_it_works.join(' ')] : [])]);
	const releaseLink = $derived(versionLink(p));
	const email = $derived(p.support_email ?? '');
	const support = $derived(safeLink(p.support_url));
	// Contact copies the email (no mailto: many people have no mail app set up); with no email it opens the support page.
	let copied = $state(false);
	let copiedTimer: ReturnType<typeof setTimeout> | undefined;
	async function copyEmail() {
		try {
			if (!(await copyText(email))) throw new Error('copy');
			copied = true;
			clearTimeout(copiedTimer);
			copiedTimer = setTimeout(() => (copied = false), 1600);
		} catch {
			toasts.push(email, 'ok');
		}
	}
	const updatedOn = $derived(p.updated ? date(p.updated + 'T12:00:00Z') : '');
	const updatedShort = $derived(p.updated ? shortDate(p.updated, appLocale()) : '');

	// Overview / Can access tabs, Install top right beside close, facts line at the bottom.
	// A third tab, Choices, holds the extra block (Your choices and Limits) when it shows: only for installed plugins (ApproveAccess shows then).
	type Tab = 'overview' | 'access' | 'choices';
	let tab = $state<Tab>('overview');
	// The events line ("Be told right away when: a, b, c…") becomes a short line with a count and the events one tap away.
	const evPrefix = $derived(t('plugins.canEvents', { events: '\u0000' }).split('\u0000')[0]);
	type Item = { text: string; events?: string[]; change?: boolean; privacy?: boolean };
	const items = $derived<Item[]>(can.map((c): Item => {
		if (evPrefix && c.startsWith(evPrefix)) return { text: evPrefix.replace(/[:\s]+$/, ''), events: c.slice(evPrefix.length).split(/,\s*(?![^()]*\))/).filter(Boolean) };
		return { text: c, change: !/own folder|nowhere else|only reach|locked/i.test(c) && /change|send|start|delete|remove|add|make|download|post|any /i.test(c) };
	}).concat(scopeWarnings(p.scope_groups).map((w) => ({ text: w, privacy: true }))));
	// What it asks for in memory and processes stays a plain muted line under the list.
	const asked = $derived(resourcesLine(p.resources));
	const hasChoices = $derived(!!extra && !!p.installed);
	const tabs = $derived<[Tab, string][]>([['overview', t('plugins.info.overview')], ['access', t('plugins.info.access', { n: items.length })], ...(hasChoices ? [['choices', t('plugins.info.choices')] as [Tab, string]] : [])]);
	$effect(() => { if (tab === 'choices' && !hasChoices) tab = 'overview'; });
	// Waiting for an OK or a folder: open on Choices, once when that starts, so a later reload leaves the chosen tab alone.
	const waiting = $derived(hasChoices && (!!p.needs_approval?.length || foldersMissing(p)) ? p.id : '');
	$effect(() => { if (waiting) tab = 'choices'; });
	let tabEls: HTMLButtonElement[] = $state([]);
	function tabKey(e: KeyboardEvent, i: number) {
		const n = tabs.length;
		const to = e.key === 'ArrowRight' ? (i + 1) % n : e.key === 'ArrowLeft' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1;
		if (to < 0) return;
		e.preventDefault();
		tab = tabs[to][0];
		tabEls[to]?.focus();
	}
</script>

{#snippet evList(ev: string[])}<ul class="evs">{#each ev as e (e)}<li>{e}</li>{/each}</ul>{/snippet}

{#snippet tabBar()}
	<div class="tabs" role="tablist" aria-label={name}>
		{#each tabs as [id, label], i (id)}<button bind:this={tabEls[i]} type="button" role="tab" id="pt-{id}" aria-controls="pp-{id}" aria-selected={tab === id} tabindex={tab === id ? 0 : -1} class:on={tab === id} onclick={() => (tab = id)} onkeydown={(e) => tabKey(e, i)}>{label}</button>{/each}
	</div>
{/snippet}

{#snippet accessPane()}
	<ul class="can small">
		{#each items as i (i.text)}
			{#if i.events}<li class="evi"><details><summary><Icon name="check" size={15} /><span>{i.text}</span><span class="cnt">{t('plugins.info.events', { n: i.events.length })}</span><Icon name="chevronDown" size={14} /></summary>{@render evList(i.events)}</details></li>
			{:else if i.privacy}<li class="priv"><Icon name="info" size={15} /><span dir="auto">{i.text}</span><span class="ptag">{t('plugins.info.privacy')}</span></li>
			{:else}<li class:chg={i.change}><Icon name="check" size={15} /><span dir="auto">{i.text}</span></li>{/if}
		{/each}
	</ul>
	{#if asked}<p class="small muted" dir="auto">{asked}</p>{#if noCaps}<p class="small muted" data-testid="plugin-no-caps">{t('plugins.noCaps')}</p>{/if}{/if}
	{#if p.installed}<PluginPagesLinks id={p.id} /><PluginActivity id={p.id} />{/if}
	{#if details.length}<p class="also small muted"><Icon name="info" size={14} /><span>{details.join(' · ')}</span></p>{/if}
{/snippet}

{#snippet panes()}
	<div class="panes">
		<div class="pane" role="tabpanel" id="pp-overview" aria-labelledby="pt-overview" hidden={tab !== 'overview'} inert={tab !== 'overview'}><ClampText lines={8} fill>{#each aboutParas as para, i (i)}<p class="small about" dir="auto">{para}</p>{/each}</ClampText></div>
		<div class="pane" role="tabpanel" id="pp-access" aria-labelledby="pt-access" data-testid="plugin-reach" hidden={tab !== 'access'} inert={tab !== 'access'}>{@render accessPane()}</div>
		{#if hasChoices && extra}<div class="pane" role="tabpanel" id="pp-choices" aria-labelledby="pt-choices" data-testid="plugin-choices" hidden={tab !== 'choices'} inert={tab !== 'choices'}>{@render extra()}</div>{/if}
	</div>
{/snippet}

{#snippet acts()}
	<div class="acts pills" data-testid="plugin-acts">
		{@render actions()}
		{#if noLockTag}<details class="xs nolock" data-testid="plugin-nolock"><summary><Icon name="info" size={13} />{t('plugins.noLockTag')}</summary><p class="small">{noLockNotice(noLockReason)} {t('plugins.noLockRisk')}</p><a class="small" href={NO_LOCK_DOCS} target="_blank" rel="noopener noreferrer" data-testid="plugin-nolock-docs">{t('plugins.noLockLearn')}<Icon name="arrowUpRight" size={13} /></a></details>{/if}
	</div>
{/snippet}

{#snippet logo(size: number)}
	{@const src = pluginIcon(p, size)}
	{#if src && !broken.has(src)}<img class="pic" {src} alt="" width={size} height={size} style:--pic={size + 'px'} onerror={() => broken.add(src)} />{:else}<span class="pic none" aria-hidden="true" style:--pic={size + 'px'}>{name.slice(0, 1)}</span>{/if}
{/snippet}

{#snippet devLinks()}
	{#if devs.length > 1}
		<span class="muted devlbl">{t('plugins.factDevelopers')}</span>
		<ul class="devlist">
			{#each devs as d (d)}<li><a class="dev" href={devLink(d)} target="_blank" rel="noopener noreferrer"><Avatar name={d} src={devPicture(d)} bare={isProject(d)} size={20} />{d}</a></li>{/each}
		</ul>
	{:else if devs.length}
		<a class="dev" href={devLink(devs[0])} target="_blank" rel="noopener noreferrer"><Avatar name={devs[0]} src={devPicture(devs[0])} bare={isProject(devs[0])} size={20} />{devs[0]}</a>
	{:else if p.author}
		{#if isProject(p.author)}<a class="dev" href={devLink('HolyArrs')} target="_blank" rel="noopener noreferrer"><Avatar name="HolyArrs" src={devPicture('HolyArrs')} bare size={20} />HolyArrs</a>{:else}<span class="dev"><Avatar name={p.author} src={devPicture(p.author)} size={20} />{p.author}</span>{/if}
	{/if}
{/snippet}

{#snippet factRows()}
	<dt>{t('plugins.factVersion')}</dt><dd class="mono ver" title={shownVersion(p)}>{#if releaseLink}<a href={releaseLink} target="_blank" rel="noopener noreferrer" class="ext">{shownVersion(p)}</a>{:else}{shownVersion(p)}{/if}</dd>
	{#if p.stats?.downloads != null}<dt>{t('plugins.factDownloads')}</dt><dd class="dl" data-testid="plugin-downloads" title={t(p.stats.downloads === 1 ? 'plugins.download' : 'plugins.downloads', { n: shortCount(p.stats.downloads, appLocale()) })}><span class="dfull">{t(p.stats.downloads === 1 ? 'plugins.download' : 'plugins.downloads', { n: shortCount(p.stats.downloads, appLocale()) })}</span><span class="dnum" aria-hidden="true"><Icon name="download" size={12} />{shortCount(p.stats.downloads, appLocale())}</span></dd>{/if}
	{#if p.updated}<dt>{t('plugins.factUpdated')}</dt><dd class:fresh={freshUpdate(p)} title={updatedOn} data-testid="plugin-updated">{updatedShort}</dd>{/if}
	{#if p.size}<dt>{t('plugins.factSize')}</dt><dd>{bytes(p.size)}</dd>{/if}
	{#if repo}<dt>{t('plugins.factSource')}</dt><dd class="repo"><a href={repo} target="_blank" rel="noopener noreferrer" class="ext src" title={shortRepo} aria-label={`${t('plugins.factSource')}: ${shortRepo}`}>{#if onGithub}<svg class="gh" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true"><path fill="currentColor" d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z"/></svg>{/if}<span class="rn">{repoName}</span>{#if p.stats?.stars != null}<span class="stars" data-testid="plugin-stars" aria-label={t('plugins.stars', { n: p.stats.stars })}><Icon name="star" size={12} />{shortCount(p.stats.stars, appLocale())}</span>{/if}<svg class="out" viewBox="0 0 12 12" width="10" height="10" aria-hidden="true"><path d="M4 2h6v6M10 2 3 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg></a></dd>{/if}
	{#if email}<dt>{t('plugins.contact')}</dt><dd class="ct" data-testid="plugin-contact"><button type="button" class="src" title={email} aria-label={`${t('plugins.contact')}: ${email}`} onclick={copyEmail}><Icon name={copied ? 'check' : 'mail'} size={14} /><span class="rn">{copied ? t('plugins.copied') : t('plugins.contact')}</span></button></dd>
	{:else if support}<dt>{t('plugins.contact')}</dt><dd class="ct" data-testid="plugin-contact"><a class="src" href={support} target="_blank" rel="noopener noreferrer"><Icon name="mail" size={14} /><span class="rn">{t('plugins.contact')}</span></a></dd>{/if}
{/snippet}

<div class="info modal clean tabbed" data-testid="plugin-detail" data-id={p.id}>
	<header class="dhead">
		{@render logo(64)}
		<div class="who">
			<!-- svelte-ignore a11y_autofocus -->
			<h2 class="dname" dir="auto" tabindex="-1" autofocus>{name}</h2>
			<div class="devs small" data-testid="plugin-devs">{@render devLinks()}</div>
			<div class="xs muted meta">
				<span class="ccat">{categoryLabel(categoryOf(p))}</span>
				{#if showsSigned(p)}<span class="signed" title={t('plugins.signedHint')} data-testid="plugin-signed"><Icon name="shield" size={13} />{t('plugins.signed')}</span>{/if}
				{#if pluginState(p) === 'off' && p.disabled_reason}<span class="schip" data-testid="plugin-hint"><Icon name="pause" size={12} /><span>{offReason(p.disabled_reason)}</span></span>{:else if badge}<Badge label={badge} />{/if}
			</div>
		</div>
		{@render acts()}
	</header>
	<span class="shut"><IconButton icon="x" label={t('ui.sheet.close')} variant="tinted" size="sm" tooltip={false} onclick={onclose} data-testid="plugin-detail-close" /></span>
	<div class="a-body">
		{@render tabBar()}
		{@render panes()}
		<dl class="factline foot small" data-testid="plugin-chips">{@render factRows()}</dl>
	</div>
</div>

<style>
	.info { display: grid; gap: var(--s-4); min-width: 0; }
	.dhead { display: flex; gap: var(--s-4); align-items: center; min-width: 0; }
	.shut { align-self: flex-start; margin-inline-start: auto; flex: none; }
	.who { min-width: 0; display: grid; gap: var(--s-1); }
	.dname:focus { outline: none; }
	.dname { margin: 0; font: var(--t-headline); font-size: 22px; font-weight: 650; letter-spacing: normal; overflow-wrap: anywhere; }
	.pic { flex: none; width: var(--pic); height: var(--pic); border-radius: calc(var(--pic) * 0.23); object-fit: contain; box-shadow: 0 0 0 1px var(--line); }
	.pic.none { display: grid; place-items: center; background: var(--surface-2); font-weight: var(--weight-semibold); font-size: calc(var(--pic) * 0.4); color: var(--text-muted); }
	.devs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s-1) var(--s-2); }
	.dev { display: inline-flex; align-items: center; gap: 6px; color: var(--text); text-decoration: none; }
	.dev:hover { text-decoration: underline; }
	.dev img { width: 20px; height: 20px; border-radius: 50%; background: var(--surface-2); }
	.meta { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--s-2); row-gap: var(--s-1); }
	.signed { display: inline-flex; align-items: center; gap: var(--s-1); }
	.acts { display: flex; flex-wrap: wrap; gap: var(--s-2); }
	/* The tag opens to say why there is no lock here, what that means, and where to read more. */
	.nolock { margin: 0; color: var(--wait); }
	.nolock summary { display: inline-flex; align-items: center; gap: var(--s-1); cursor: pointer; min-height: 32px; }
	.nolock p { margin: 4px 0; color: var(--text); }
	.nolock a { display: inline-flex; align-items: center; gap: 4px; color: var(--accent); }
	.about { margin: 0; overflow-wrap: anywhere; }
	.can { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s-2); }
	.can li { display: flex; gap: var(--s-2); align-items: flex-start; min-width: 0; }
	.can li > span { min-width: 0; overflow-wrap: anywhere; }
	.can li :global(svg) { flex: none; margin-top: 2px; color: var(--ok, currentColor); }

	.ext { color: var(--text); }
	/* The dialog: one grid, the parts placed by name. It fits a 1366 x 768 screen; phones scroll. */

	/* A long line (a list of hosts) spans the card instead of growing tall; it is never cut short. */
	.can li:only-child { grid-column: 1 / -1; }

	.devlbl { flex-basis: 100%; font-size: 12px; }
	.devlist { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 6px; }
	.devlist .dev { padding: 2px 10px 2px 2px; border-radius: var(--r-pill); background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); }
	.ccat { display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--accent) 16%, var(--surface-2)); color: var(--text); font-weight: 600; }
	/* The buttons are pills, like the card's Install; every action button has the same size, padding, type and radius. */
	.pills :global(.ui-btn) { box-sizing: border-box; height: 32px; min-height: 32px; min-width: 0; padding: 0 14px; gap: 5px; font-size: 13px; font-weight: 600; line-height: 1; }
	.pills :global(.ui-btn svg) { width: 14px; height: 14px; }
	.pills :global(.ui-btn) { border-radius: var(--r-btn); }
	/* Detail chips: always one row. Narrower dialogs get smaller chips; the repo name, then downloads, shorten with an ellipsis; Contact turns to its icon on a phone. */

	.stars { display: inline-flex; align-items: center; gap: 3px; margin-left: 6px; color: var(--text-muted); font-variant-numeric: tabular-nums; }

	/* P6b square hero: a narrower dialog; the band holds logo, name, developer, category, Signed and the buttons under the name; then detail chips, About, Can access. */

	/* Dialog actions: every one is a pill like Install; the quiet ones sit on a raised surface so they read as buttons on the band. */
	.pills :global(.ui-btn:not(.primary)) { background: var(--surface-1); box-shadow: 0 0 0 1px var(--line-strong), 0 1px 2px color-mix(in srgb, var(--shade, #000) 10%, transparent); }
	.pills :global(.ui-btn:not(.primary):hover:not(:disabled)) { background: var(--surface-2); }
	/* Why a plugin is off: a small chip, not loose text. */
	.schip { align-self: center; display: inline-flex; align-items: center; gap: 6px; background: color-mix(in srgb, var(--wait) 14%, var(--surface-1)); box-shadow: 0 0 0 1px color-mix(in srgb, var(--wait) 32%, var(--line)); color: var(--text); min-height: var(--pill-h); padding: 4px 10px; box-sizing: border-box; border-radius: 12px; font: var(--pill-font); line-height: 1.3; }
	.schip > span { display: inline-block; }
	.schip > span::first-letter { text-transform: uppercase; }
	.schip :global(svg) { flex: none; color: var(--wait); }
	/* Source chip: the one link to the plugin's repo, so it reads as a button. */
	.src { font: inherit; border: 0; display: inline-flex; align-items: center; gap: 6px; min-height: 24px; max-width: 100%; padding: 0 var(--cpx, 10px); border-radius: var(--r-pill); background: var(--surface-1); font-size: var(--cfs, inherit); white-space: nowrap; box-shadow: 0 0 0 1px var(--line-strong); color: var(--text); font-weight: 600; text-decoration: none; cursor: pointer; transition: background-color 150ms ease, box-shadow 150ms ease; }
	.src:hover { background: var(--surface-2); box-shadow: 0 0 0 1px var(--text-muted, var(--line-strong)); }
	.src:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.src .rn { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.gh, .out { flex: none; }
	.out { opacity: 0.6; }
	.src:hover .out { opacity: 1; }

	/* Surfaces S1-S3 on the P6b dialog. --tint is the icon's main colour; .wash is the header band behind the logo, name and buttons. */

	/* S1 soft material: the icon itself, blurred and enlarged, under a frosted layer, as behind an Apple TV app page. */
	/* S2 tinted glass: the icon's colour washes the whole top of the dialog and fades into the page. */
	/* S3 bezel tray: a tinted plate set in the grey tray; About and Can access sit in their own plates. */

	/* S4: S3's raised panels, with S2's wash of the icon colour across the header. */

	/* The dialog's parts come in one after another the first time it opens. */

	@keyframes part-in { from { opacity: 0; transform: translateY(8px); filter: blur(4px); } }
	/* Wide window (fit-to-screen): About beside Can access, approvals across the bottom, so nothing scrolls on desktop. */
	@media (min-width: 1100px) {

		/* The two columns end on one line: About (and Your choices under it, when a plugin waits for approval) is as tall as Can access. */

		/* No approvals under About: About takes the whole height beside Can access, so both cards end on one line. */

	}

	/* One clean window like the theme window: no boxed band, close top right, actions beside the name, one facts line, About | Can access. */
	.clean { position: relative; display: grid; gap: var(--s-4); grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); grid-template-areas: 'hd ac' 'fc fc' 'ab rc' 'sc sc' 'ex ex'; align-items: start; }
	.clean .dhead { grid-area: hd; align-items: center; padding-inline-end: 0; }
	.clean .acts { grid-area: ac; justify-self: end; align-self: center; align-items: center; gap: 8px; margin-inline-end: 44px; }
	.clean .shut { position: absolute; top: 0; inset-inline-end: 0; }

	.clean .devs .dev { padding: 0; background: none; box-shadow: none; }
	.clean .pic { border-radius: 22%; }

	.factline { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 0; margin: 0; padding-block: 10px; color: var(--text-muted); --cfs: 13px; --cpx: 0px; }
	.factline dt { display: none; }
	.factline dd { margin: 0; display: inline-flex; align-items: center; white-space: nowrap; }
	/* Every fact has its dot in a fixed space before it, and the line starts that much further out, where it is clipped:
	   the first fact of any line, wrapped or not, shows no dot. */
	.factline { --dot: 24px; margin-inline-start: calc(-1 * var(--dot)); clip-path: inset(0 -4px 0 calc(var(--dot) - 4px)); background: linear-gradient(var(--line), var(--line)) no-repeat right top / calc(100% - var(--dot)) 1px; }
	:global([dir='rtl']) .factline { clip-path: inset(0 calc(var(--dot) - 4px) 0 -4px); background-position: left top; }
	.factline dd::before { content: '·'; flex: none; width: var(--dot); text-align: center; color: var(--text-muted); }
	/* A phone wraps the line, and a wrapped line must not start with a dot: the facts sit apart by gaps alone. */
	@media (max-width: 600px) { .factline { --dot: 0px; gap: 4px 14px; } .factline dd::before { content: none; } }
	.factline .dnum { display: none; }
	.factline .src { min-height: 0; padding: 0; background: none; box-shadow: none; color: var(--text); font-weight: 500; }
	.factline .src:hover { background: none; box-shadow: none; text-decoration: underline; }
	.factline .ext { color: var(--text); }
	.factline .stars { margin-inline-start: 6px; }
	.clean :global(.scopes .warn) { padding: 8px 10px; border-radius: var(--r-btn); background: color-mix(in srgb, var(--wait) 10%, var(--surface-1)); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--wait) 28%, var(--line)); color: var(--text); }
	.clean :global(.scopes .warn svg) { color: var(--wait); }
	.clean .acts :global(.ui-btn) { height: 32px; min-height: 32px; padding: 0 14px; border-radius: var(--r-btn); font-size: 13px; font-weight: 600; }
	.clean .acts :global(.ui-btn.primary) { background: var(--accent-fill, var(--accent)); }
	.clean .acts :global(.dtools) { display: inline-flex; gap: 8px; }
	.clean .acts :global(.dtools .ui-ibtn), .clean .acts :global(.dtools .trigger) { width: 32px; height: 32px; border-radius: 50%; background: var(--surface-2); color: var(--text); }
	.clean .acts :global(.dtools .ui-ibtn:hover), .clean .acts :global(.dtools .trigger:hover) { background: var(--surface-3, var(--line)); }
	@media (max-width: 767px) {
		.clean { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'hd' 'ac' 'fc' 'ab' 'rc' 'sc' 'ex'; }
		.clean .dhead { padding-inline-end: 44px; }
		.clean .acts { justify-self: start; margin-inline-end: 0; }
		.clean .acts :global(.ui-btn) { height: 40px; min-height: 40px; }
		.clean .acts :global(.dtools .ui-ibtn), .clean .acts :global(.dtools .trigger) { width: 44px; height: 44px; }
	}
	/* The tabbed window. */
	.clean.tabbed { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'hd' 'bd' 'ex'; }
	.tabbed .dhead { padding-inline-end: 48px; }
	.a-body { grid-area: bd; display: grid; gap: var(--s-4); min-width: 0; align-content: start; }
	.cnt { display: inline-flex; align-items: center; justify-content: center; margin-inline-start: 4px; background: var(--surface-2); color: var(--text-muted);  white-space: nowrap; min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); font-variant-numeric: tabular-nums; }
	.evi details > summary { list-style: none; display: flex; gap: var(--s-2); align-items: center; cursor: pointer; min-height: 24px; }
	.evi details > summary::-webkit-details-marker { display: none; }
	.evi details > summary > :global(svg:last-child) { color: var(--text-muted); transition: rotate 150ms ease-out; flex: none; }
	.evi details[open] > summary > :global(svg:last-child) { rotate: 180deg; }
	.evs { list-style: none; margin: 8px 0 0; padding: 0 0 0 23px; display: flex; flex-wrap: wrap; gap: 4px 6px; }
	.evs li { display: inline-flex; align-items: center; background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); white-space: nowrap; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.can li.chg > :global(svg), .priv > :global(svg) { color: var(--wait) !important; }
	.ptag { flex: none; margin-inline-start: auto; padding-inline-start: 8px; font-size: 12px; color: var(--text-muted); white-space: nowrap; }
	.also { display: flex; gap: 8px; align-items: flex-start; margin: 0; }
	.also :global(svg) { flex: none; margin-top: 2px; }
	.tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--line); }
	.tabs button { font: inherit; font-size: 13px; font-weight: 600; padding: 8px 12px; min-height: 40px; border: 0; background: none; color: var(--text-muted); border-bottom: 2px solid transparent; margin-bottom: -1px; cursor: pointer; transition: color 150ms ease; }
	.tabs button.on { color: var(--text); border-bottom-color: var(--text); }
	.tabs button:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: -2px; border-radius: 6px; }
	/* Every pane sits in one grid cell, so the window keeps the height of its tallest pane and never jumps between tabs. */
	.panes { display: grid; min-width: 0; }
	.pane { grid-area: 1 / 1; display: grid; gap: var(--s-3); align-content: start; min-width: 0; }
	.pane[hidden] { display: grid; visibility: hidden; }
	/* Fixed-size window (app.css, .addon-win): the tabs body takes the room left, About fills it with whole lines, Can access scrolls inside it. */
	/* A short screen (a phone held sideways) skips this, so the whole window scrolls instead. */
	@media (min-width: 768px) and (min-height: 520px) {
		.clean.tabbed { flex: 1; min-height: 0; grid-template-rows: auto minmax(0, 1fr) auto; }
		.tabbed .a-body { align-self: stretch; min-height: 0; grid-template-rows: auto minmax(0, 1fr) auto; }
		.tabbed .panes { min-height: 0; grid-template-rows: minmax(0, 1fr); }
		.tabbed .pane { min-height: 0; overflow-y: auto; overscroll-behavior: contain; }
		#pp-overview { display: flex; flex-direction: column; }
	}
	.foot { padding-bottom: 0; }
	/* Install: top right, beside close. On phones it takes its own full-width row under the name. */
	.tabbed .acts { grid-area: auto; margin: 0; justify-self: auto; align-self: auto; }
	.dhead { flex-wrap: wrap; }
	.dhead > .acts { margin-inline-start: auto; align-self: flex-start; flex: 0 1 auto; min-width: 0; justify-content: flex-end; }
	/* The name keeps room for a few words; actions that would squeeze it below that move to their own row. */
	@media (min-width: 768px) { .who { flex: 1 1 14rem; } }
	@media (max-width: 767px) {
		.dhead > .acts { margin-inline: 0 -48px; flex: 1 1 100%; }
		/* Each button keeps its whole label: rows fill edge to edge and wrap, never squeeze a label to "S…". */
		.dhead > .acts :global(.ui-btn) { flex: 1 1 auto; height: 40px; min-height: 40px; }
	}
</style>
