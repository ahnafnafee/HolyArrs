<!-- The real Home page, drawn with demo data for a Themes card (lib/accounts/ThemeMini.svelte). The same parts as
     +page.svelte (greeting, Home/System switch, HomeOverview's bento, the Just arrived row and Coming up) and the same styles, copied
     below from +page.svelte, fed with free films and shows from demo-titles.ts instead of the server. Nothing here calls the server. -->
<script lang="ts">
	import HomeOverview from './HomeOverview.svelte';
	import { createHomeAttention } from './home-attention.svelte.ts';
	import { createHomeOverview } from './home-overview.svelte.ts';
	import { createHomeDownloads } from './home-downloads.svelte.ts';
	import { createHomeDisk } from './home-disk.svelte.ts';
	import { arrivedHead, homeStrip, type HomeAnswer, type HomeCard, type HomeRow } from './home.ts';
	import { homeGreeting } from './home-line.ts';
	import { artGone, lightOnDark } from './art-check.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { proxied, sized } from '#lib/core/tmdb-image.ts';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import ArtPill from '#lib/ui/ArtPill.svelte';
	import Shelf from '#lib/ui/Shelf.svelte';
	import WideCard from '#lib/ui/WideCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import type { Fresh } from '#lib/ui/fresh.ts';
	import type { Ask, LibraryFolder } from '#lib/core/types.ts';
	import type { Health } from '#lib/health/index.ts';
	import { demoFor, type Demo } from '#lib/accounts/index.ts';

	let { k, small = true }: { k: string; small?: boolean } = $props();

	// Small cards take the 500px copy of each still; the big preview keeps the 1280px one.
	const still = (d: Demo) => (small ? d.b.replace('/1280px-', '/500px-') : d.b);
	// svelte-ignore state_referenced_locally
	const picks = demoFor(k, 14);
	const now = new Date();
	now.setHours(20, 0, 0, 0);
	const day = 86400000;
	const iso = (ms: number) => new Date(now.getTime() + ms).toISOString();
	let id = 1;
	const card = (d: Demo, line?: string, at?: string): HomeCard => ({ key: `d${id}`, kind: d.k, title_id: id++, name: d.n, year: d.y ?? undefined, line, href: '/', backdrop: still(d), poster: d.p || undefined, at });
	const shows = picks.filter((d) => d.k === 'show');
	const movies = picks.filter((d) => d.k === 'movie');
	const withPoster = movies.filter((d) => d.p);
	const home: HomeAnswer = {
		rows: ['attention', 'arrived', 'new_season', 'discover'] as HomeRow[],
		owner: true,
		kid: false,
		new_seasons: shows.slice(0, 1).map((d) => card(d, t('accounts.theme.demo.seasonAdded'))),
		arrived: movies.filter((d) => !d.p).slice(0, 7).map((d, i) => card(d, undefined, iso(-(i + 1) * 5 * 3600000))),
		soon: [...withPoster.slice(0, 3).map((d, i) => card(d, t(i ? 'accounts.theme.demo.inCinemas' : 'accounts.theme.demo.digital'), iso((i + 1) * day))), ...shows.slice(1, 3).map((d, i) => card(d, t('accounts.theme.demo.episode', { n: i + 3 }), iso((i + 2) * day)))],
		following: [],
		missing_count: 0,
		ask_progress: {},
		library: { movie: { titles: 412, parts: 412, items: 412, on_disk: 398, missing: 14, downloading: 0, size: 3.1e12 }, show: { titles: 86, parts: 301, items: 4120, on_disk: 4010, missing: 110, downloading: 0, size: 2.4e12 } }
	};
	const toApprove = withPoster.slice(3, 6).map((d, i) => ({ id: i + 1, kind: 'movie', tmdb_id: '', name: d.n, poster: d.p, state: 'pending', state_label: '' }) as unknown as Ask);
	const folders = [{ id: 1, path: '/media', kind: 'movie', label: '', default_pick_rules_id: null, free_space: 2.2e12, health: 'ok', health_reason: '' }] as LibraryFolder[];
	const health = { sources: [{ name: 'Source', state: 'ok' }], downloaders: [{ name: 'Downloader', state: 'ok' }] } as Health;
	const tileArt = { pop: picks.slice(-3).map(still), soon: [], week: { count: 0, posters: [] }, building: false };
	const rows = home.rows;

	const attentionView = createHomeAttention({ checks: null, health, settled: true, uncheckedParts: false, folders, owner: true, rows, admin: true, downloads: [], manager: true, uncheckedDl: false, uncheckedHealth: false, home, asks: [], askCounts: null, toApprove, waitingTotal: toApprove.length });
	const overview = createHomeOverview({ manager: true, kid: false, home, now, rows, owner: true, canAsk: true, get libCards() { return attentionView.libCards; }, get showDisk() { return attentionView.showDisk; }, fetchingAll: [], get waiting() { return attentionView.waiting; } });
	const downloading = createHomeDownloads({ get waiting() { return attentionView.waiting; }, askPic: overview.askPic, fetchingAll: [], manager: true, downloads: [] });
	const disk = createHomeDisk({ checks: null, folders, uncheckedFolders: false, get diskTotal() { return attentionView.diskTotal; }, settled: true, get worst() { return attentionView.worst; }, get fixes() { return attentionView.fixes; }, get unchecked() { return attentionView.unchecked; }, uncheckedDl: false, get dlCount() { return downloading.dlCount; }, get speed() { return downloading.speed; }, stageWords: downloading.stageWords });
	const greeting = homeGreeting({ name: 'Alex', displayName: 'Alex', now });
	const news = t('home.waiting2', { n: '3' });
	function strip(c: HomeCard, type: string): Fresh | null {
		const own = homeStrip(c);
		if (own || !c.line || type === 'home_arrived') return own;
		return { kind: type === 'home_soon' ? 'coming' : 'new_season', text: serverWords(c.line) };
	}
</script>

<div class="home">
	<div class="top">
		<p class="greet page-title">{greeting}</p>
		<div class="top-row">
			<SegmentedControl options={[{ value: 'home', label: t('home.home'), icon: 'home' }, { value: 'system', label: t('home.system'), icon: 'gauge' }]} bind:value={overview.board} label={t('home.showOnHome')} />
			<p class="note hold">{news}</p>
			<div class="acts">
				<span class="wide-only"><Button variant="secondary" icon="search">{t('home.search')}</Button><Button variant="secondary" icon="compass">{t('home.explore')}</Button></span>
				<span class="phone-only"><IconButton icon="search" label={t('home.search')} variant="tinted" size="lg" tooltip={false} /><IconButton icon="compass" label={t('home.explore')} variant="tinted" size="lg" tooltip={false} /></span>
			</div>
		</div>
	</div>

	{#snippet picTile(p: { c: HomeCard; label: string }, cls: string, tall: boolean)}
		<a class="tile pic {cls}" href={p.c.href}>
			<img src={tall ? sized(p.c.poster || p.c.backdrop, 'poster', 400) : sized(p.c.backdrop || p.c.poster, cls === 'big' ? 'large' : 'backdrop')} alt="" decoding="async" use:artGone={() => overview.badPic.add(p.c.title_id)} />
			<span class="pill"><ArtPill text={p.label} icon={downloading.pillIcon[p.label]} /></span>
			{#if !tall && p.c.backdrop && p.c.logo && p.c.kind !== 'artist' && !overview.badLogo.has(p.c.title_id)}
				<img class="logo" src={proxied(p.c.logo)} alt={p.c.name} decoding="async" use:lightOnDark />
			{:else}
				<span class="nm" dir="auto">{p.c.name}</span>
			{/if}
			{#if p.c.line}<span class="sm">{serverWords(p.c.line)}</span>{/if}
		</a>
	{/snippet}

	<HomeOverview {overview} {disk} admin={true} settled={true} {attentionView} uncheckedParts={false} retrying={false} retry={() => {}} approver={true} kid={false} uncheckedAsks={false} {downloading} fetchingAll={[]} {home} uncheckedDl={false} {now} uncheckedHealth={false} {health} {picTile} {tileArt} />
	{#each rows as row (row)}
		{#if row === 'arrived'}
			{@const cards = overview.below(home.arrived)}
			<div class="wide-row" data-testid="home_arrived">
				<Shelf {...arrivedHead(home.arrived, now.getTime())} href="/" item="var(--title-item)">
					{#each cards as c (c.key)}
						<WideCard cover title={c.name} kind={c.kind} typed row="home_arrived" href={c.href} image={c.backdrop} poster={c.poster} logo={null} subtitle={serverWords(c.line)} fresh={strip(c, 'home_arrived')} />
					{/each}
				</Shelf>
			</div>
		{:else if row === overview.upAt && overview.comingUp.length}
			<section class="up" data-testid="home_coming_up">
				<header class="up-head">
					<h2>{t('home.comingUp')}</h2>
					<a class="up-more" href="/">{t('home.calendar')}<Icon name="chevronRight" size={14} /></a>
				</header>
				<ul class="up-list">
					{#each overview.comingUp as u (u.key)}
						{@const art = u.c.backdrop || u.c.poster}
						<li>
							<a class="up-line" href={u.c.href}>
								<span class="up-th" aria-hidden="true">{#if art}<img src={sized(art, 'backdrop', 130)} alt="" decoding="async" />{:else}<Icon name={overview.kindIcon(u.c.kind)} size={16} />{/if}</span>
								<span class="up-t"><b dir="auto">{u.c.name}</b><span>{u.sub}</span></span>
								<span class="up-when" class:now={u.now}>{u.when}</span>
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	{/each}
</div>

<style>
	.finish-setup:empty { display: none; }
	.finish-setup { margin-bottom: var(--s-4); }
	/* The same sizes as Explore: 279px wide cards at a 1536px window, 5px gaps on wide rows, one 32px rhythm between blocks. The sheet colours live here so the tiles and the Welcome card share them. */
	.home {
		container: home / inline-size; --title-item: max(200px, calc((1280px - 96px) / 5.16)); --poster-item: 168px; --home-gap: 32px; display: flex; flex-direction: column; gap: var(--home-gap); padding-bottom: 48px;
		/* One flat card, as in Settings: the panel colour and a hairline, no gradient or long shadow. */ --sheet-a: var(--surface-1); --sheet-b: var(--surface-1);
		--edge: 0 0 0 1px var(--line);
		--drop: 0 0 #0000;
		--well: light-dark(rgb(20 24 40 / 4%), rgb(255 255 255 / 5%));
		--track: light-dark(rgb(20 24 40 / 9%), rgb(255 255 255 / 12%));
	}
	.banner { margin-bottom: -16px; }
	.wide-row { display: contents; }
	@media (min-width: 768px) { .wide-row { --shelf-gap: 5px; }
}

	.top { display: flex; flex-direction: column; gap: 14px; margin-bottom: -8px; }
	.top :global(.ui-head) { position: absolute; width: 1px; height: 1px; margin: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
	.greet { font: var(--t-large-title); letter-spacing: var(--t-large-title-track); text-wrap: balance; overflow-wrap: anywhere; }
	.top-row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 14px; min-height: 44px; }
	/* Wider pads only where there is room; small phones keep the control's own 8px, so long words (Finnish, Hungarian) fit. */
	@media (min-width: 421px) { .top-row :global(.ui-seg button) { padding: 0 16px; } }
	.note { min-width: 0; flex: 1 1 120px; color: var(--text-muted); font: var(--t-callout); line-height: 1.35; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
	.note .dot { display: inline-block; width: 8px; height: 8px; margin-inline-end: 8px; vertical-align: 1px; border-radius: 50%; background: var(--text-faint); }
	.note .dot.ok { background: var(--ok); }
	.note .dot.wait { background: var(--wait); }
	.note .dot.fail { background: var(--fail); }
	.acts { margin-inline-start: auto; display: flex; }
	.wide-only { display: flex; gap: 8px; }
	.phone-only { display: none; gap: 8px; }

	/* The tile is the flat Settings card: the panel colour and a hairline. */
	.tile {
		position: relative; isolation: isolate; min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 16px 18px; border: 0; border-radius: calc(20px * var(--radius-scale)); overflow: hidden;
		color: var(--text); text-align: start; font: inherit; background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b)); box-shadow: var(--edge), var(--drop);
		transition: transform var(--dur) var(--ease-out), box-shadow var(--dur) var(--ease-out), opacity var(--dur-fast) var(--ease-out);
	}
	a.tile { cursor: pointer; }
	.sm { margin-top: 5px; font: var(--t-footnote); color: var(--text-muted); overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
	.sm.two > span { display: block; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.sk { margin-top: auto; display: flex; flex-direction: column; gap: 8px; }

	/* Picture tiles: the picture fills the tile; a glass pill says what it is and the title sits on a dark fade at the foot (white in both themes). */
	.pic { justify-content: flex-end; color: #fff; background: #17181d; box-shadow: var(--drop); }
	.pic > img:first-child { position: absolute; inset: 0; z-index: -2; width: 100%; height: 100%; object-fit: cover; object-position: center 28%; transition: transform var(--dur-slow) var(--ease-out); }
	a.pic:hover > img:first-child { transform: scale(1.03); }
	.pic::after { content: ''; position: absolute; inset: 0; z-index: -1; background: linear-gradient(0deg, rgb(0 0 0 / 80%), rgb(0 0 0 / 30%) 38%, transparent 62%); }
	/* The bright edge sits over the picture. */
	.pic::before { content: ''; position: absolute; inset: 0; z-index: 1; border-radius: inherit; pointer-events: none; box-shadow: inset 0 1px 0 rgb(255 255 255 / 22%), inset 0 0 0 1px rgb(255 255 255 / 10%); }
	.pill { position: absolute; top: 12px; inset-inline-start: 12px; display: flex; }
	.pic .nm { font: 800 22px / 1.1 var(--font-display); letter-spacing: -0.02em; overflow: hidden; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
	.pic.big .nm { font-size: 32px; letter-spacing: -0.03em; }
	.pic .logo { width: auto; height: auto; max-width: 55%; max-height: 72px; margin: 4px 0 2px; object-fit: contain; object-position: left bottom; filter: drop-shadow(0 2px 10px rgb(0 0 0 / 50%)); }
	:global([dir='rtl']) .pic .logo { object-position: right bottom; }
	.pic.big .logo { max-height: 104px; }
	/* A dark wordmark (black letters made for light posters) is drawn white, its shape unchanged, like on the title page. */
	.pic .logo:global(.dark) { filter: brightness(0) invert(1) drop-shadow(0 2px 10px rgb(0 0 0 / 50%)); }
	.pic .sm { color: rgb(255 255 255 / 86%); font: 600 12px / 1.3 var(--font-ui); -webkit-line-clamp: 1; line-clamp: 1; }
	.ask-stack img { width: 38px; height: auto; aspect-ratio: 2 / 3; object-fit: cover; border-radius: calc(7px * var(--radius-scale, 1)); margin-inline-start: -12px; background: var(--surface-3); box-shadow: 0 0 0 2.5px var(--sheet-b), 0 6px 14px -4px color-mix(in srgb, var(--shade, #000) 35%, transparent); }
	.ask-stack img:first-child { margin-inline-start: 0; }
	.flow span { font: var(--t-footnote); color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.dl-list span { color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.ft > span:last-child { font: var(--t-footnote); color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

	/* Two columns (a narrow window, a tablet, a phone): the big tiles keep their two-by-two, the tall one becomes one row, an odd last tile spans the row, and everything inside a tile takes its compact size (the rows are 132px here). */
	@container home (max-width: 900px) {
		.tile { padding: 12px 14px; border-radius: calc(18px * var(--radius-scale)); }
		.pill { top: 10px; inset-inline-start: 10px; }
		.pic .nm { font-size: 18px; }
		.pic.big .nm { font-size: 26px; }
		.pic.big .logo { max-height: 72px; }
		.sm { line-height: 1.3; }
		.ask-stack img { width: 32px; margin-inline-start: -10px; border-radius: var(--r-sm); }
}
	/* Phones: the big tiles have less room, so two downloads show and the problem rows keep only their arrow. */
	@container home (max-width: 560px) {
}
	/* A small phone (360): the tile names still fit. */
	@container home (max-width: 340px) {
		.tile { padding-inline: 12px; }
}
	/* Phones: Search and Explore become two round buttons beside the switch; the note goes under them and keeps its line when there is a switch, so Home and System start at the same height. */
	@media (max-width: 767px) {
		.home { --home-gap: 26px; --poster-item: 54vw; --title-item: calc((100cqi - var(--shelf-gap)) / 1.6 / .78); }
		.greet { font-size: 28px; }
		.wide-only { display: none; }
		.phone-only { display: flex; }
		.top-row :global(.ui-seg) { flex: 1; }
		.top-row :global(.ui-seg button) { min-height: 44px; }
		.note { order: 3; flex-basis: 100%; font: var(--t-subhead); min-height: 1.35em; }
		.note:empty:not(.pending) { display: none; }
}

	.up { display: flex; flex-direction: column; gap: 12px; }
	.up-head { display: flex; align-items: baseline; gap: 12px; }
	.up-head h2 { font: var(--t-title2); letter-spacing: var(--t-title2-track); }
	.up-more { position: relative; margin-inline-start: auto; display: inline-flex; align-items: center; gap: 2px; min-height: 32px; color: var(--accent-text); font: var(--t-subhead); font-weight: 600; border-radius: calc(8px * var(--radius-scale, 1)); }
	.up-more::after { content: ''; position: absolute; inset: -6px 0; }
	.up-more:hover { text-decoration: underline; text-underline-offset: 3px; }
	.up-list { list-style: none; margin: 0; padding: 6px; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 6px; border-radius: calc(20px * var(--radius-scale)); background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b)); box-shadow: var(--edge), var(--drop); }
	.up-list li { min-width: 0; }
	.up-list li:nth-child(n + 3) { box-shadow: inset 0 1px 0 var(--line); }
	/* An odd last line takes the whole width, so the sheet has no empty half. */
	.up-list li:last-child:nth-child(odd) { grid-column: 1 / -1; }
	.up-line { display: flex; align-items: center; gap: 12px; min-height: 58px; padding: 0 10px; border-radius: calc(14px * var(--radius-scale, 1)); color: inherit; transition: background var(--dur-fast) var(--ease-out); }
	.up-line:hover { background: var(--well); }
	.up-line:focus-visible, .up-more:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.up-th { flex: none; width: 68px; aspect-ratio: 16 / 9; display: grid; place-items: center; border-radius: calc(8px * var(--radius-scale, 1)); overflow: hidden; background: var(--surface-3); color: var(--text-faint); box-shadow: 0 0 0 1px var(--line); }
	.up-th img { width: 100%; height: 100%; object-fit: cover; object-position: center 28%; }
	.up-t { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; }
	.up-t b { font: 600 14px / 1.3 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.up-t span { font: var(--t-footnote); color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.up-when { flex: none; font: 600 12px / 1.2 var(--font-ui); color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.up-when.now { color: var(--accent-text); }
	@container home (max-width: 700px) {
		.up-list { grid-template-columns: minmax(0, 1fr); border-radius: calc(18px * var(--radius-scale)); }
		.up-list li:nth-child(n + 2) { box-shadow: inset 0 1px 0 var(--line); }
		.up-list li:nth-child(n + 5) { display: none; }
		.up-th { width: 60px; }
}

	/* The Welcome card and the first-ask prompt are the same sheet as the tiles. Before setup the card is compact: a head line, the bar and the steps side by side. */
	.setup { display: flex; flex-direction: column; gap: 12px; padding: clamp(16px, 2.4vw, 22px); border-radius: calc(20px * var(--radius-scale)); background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b)); box-shadow: var(--edge), var(--drop); }
	.setup-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 16px; }
	.setup-title { min-width: 0; display: flex; flex-direction: column; gap: 2px; }
	.kicker { color: var(--text-muted); font: var(--t-subhead); font-variant-numeric: tabular-nums; }
	.segs { display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; gap: 4px; width: 100%; }
	.steps { list-style: none; margin: 0 -10px -6px; padding: 0; display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 4px; }
	.steps a { display: flex; align-items: center; gap: 10px; min-height: 44px; padding: 0 10px; border-radius: var(--r-btn); color: var(--text); font: var(--t-subhead); font-weight: 500; }
	.steps a:hover { background: var(--well); }
	.steps a:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.steps .done a { color: var(--text-muted); }
	.steps .dot { width: 24px; height: 24px; flex: none; display: grid; place-items: center; border-radius: 50%; background: var(--surface-1); outline: 1px solid var(--line-strong); font: var(--t-footnote); font-variant-numeric: tabular-nums; }
	.steps .done .dot { background: var(--ok); color: var(--on-art); outline: none; }
	.grow { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	/* A narrow window: two steps a row. A phone: the bar and the next-step button say it; the steps fold away. */
	@container home (max-width: 900px) { .steps { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
	@container home (max-width: 560px) {
		.steps { display: none; }
		.welcome-acts { width: 100%; }
		.welcome-acts :global(a) { flex: 1 0 auto; white-space: nowrap; }
	}

	.prompt { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 16px; padding: clamp(18px, 3vw, 28px); border-radius: calc(20px * var(--radius-scale)); background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b)); box-shadow: var(--edge), var(--drop); }

	.welcome-acts { display: flex; flex-wrap: wrap; gap: 8px; }


	/* High Contrast (forced colors) drops shadows and fills: tiles, the steps box and the ticks get a system border, focus gets a system outline, and the small coloured marks (dots, pips, the foot line, the count) keep their colours. */
	@media (forced-colors: active) {
		.home :global(:focus-visible) { outline: 2px solid Highlight !important; outline-offset: 2px; }
		.tile, .setup, .prompt, .up-list { border: 1px solid CanvasText; }
		.note .dot { forced-color-adjust: none; }
}
</style>
