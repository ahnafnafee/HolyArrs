<script lang="ts">
	// The catalog's filter window: a rail of sections on the left (tabs on a phone), one section at a time on the right. Picks are a draft until Show results.
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
		import { MusicGenreTiles } from '#lib/music/index.ts';
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { CATALOG_COUNTRIES, CATALOG_LANGS, MAX_LANG, cyclePick, emptyFilter, type CatalogFilter, type CatalogSort } from './catalog.ts';
	import { countryName, langName } from './title-words.ts';
	import { genreTilesFor, loadBrowseArt } from './genre-art.svelte.ts';
	import type { Genre } from './genres.ts';

	let { open = $bindable(false), value, genres, type = 'all', services = 0, musicGenres = [], sections, lean = false, onapply }: { open?: boolean; value: CatalogFilter; genres: Genre[]; type?: string; services?: number; /** Music: its genre tiles; a pick opens that genre's page. */ musicGenres?: { key: string; name: string; href: string; art: string; images?: string[]; hue: number }[]; /** Only these sections (default all). */ sections?: string[]; /** Search's own options only: no sort, status, no-score toggle or votes. */ lean?: boolean; onapply: (f: CatalogFilter) => void } = $props();
	const music = $derived(type === 'music');

	type Section = 'sort' | 'where' | 'genres' | 'released' | 'score' | 'language';
	let draft = $state<CatalogFilter>(emptyFilter());
	let section = $state<Section>('genres');
	$effect(() => {
		if (open) draft = structuredClone($state.snapshot(value));
	});
	// The genre pictures: Movies' for All and Movies, TV's for Shows (read once, then kept).
	const artType = $derived(type === 'shows' ? 'shows' : 'movies');
	$effect(() => {
		if (open) void loadBrowseArt(artType);
	});

	const sorts = $derived([
		{ value: 'popular', label: t('discover.catalog.popular') },
		{ value: 'score', label: t('discover.catalog.topScored') },
		{ value: 'newest', label: t('discover.catalog.newest') }
	] as { value: CatalogSort; label: string }[]);
	const langs = $derived(CATALOG_LANGS.map((code) => ({ code, name: langName(code) })).sort((a, b) => a.name.localeCompare(b.name)));
	// A country from the address stays pickable when the panel does not offer it.
	const countries = $derived([...new Set([...CATALOG_COUNTRIES, ...(draft.origin ? [draft.origin] : [])])].map((code) => ({ code, name: countryName(code) })).sort((a, b) => a.name.localeCompare(b.name)));
	// Sort cards (S2): a hint line under each name.
	const sortCards = $derived(
		sorts.map((s, i) => ({ ...s, icon: (['people', 'star', 'clock'] as IconName[])[i], hint: [t('discover.catalog.hintPopular'), t('discover.catalog.hintScore'), t('discover.catalog.hintNewest')][i] }))
	);
	// Released (R4): Any / Out now / Upcoming, then decades and years. Dates are plain YYYY-MM-DD.
	const pad = (n: number) => String(n).padStart(2, '0');
	const nowDate = new Date();
	const today = `${nowDate.getFullYear()}-${pad(nowDate.getMonth() + 1)}-${pad(nowDate.getDate())}`;
	const thisYear = nowDate.getFullYear();
	const status = $derived(draft.from === today ? 'upcoming' : draft.to === today ? 'out' : 'any');
	const statuses = $derived([{ value: 'any', label: t('discover.catalog.any') }, { value: 'out', label: t('home.outNow') }, { value: 'upcoming', label: t('mediafiles.filter.upcoming') }]);
	function setStatus(v: string) {
		if (draft.from === today) draft.from = '';
		if (draft.to === today) draft.to = '';
		if (v === 'out') draft.to = today;
		if (v === 'upcoming') draft.from = today;
	}
	const decades = $derived([
		...[2020, 2010, 2000, 1990, 1980, 1970, 1960, 1950].map((y) => ({ label: t('ui.people.decade', { decade: y }), from: `${y}-01-01`, to: `${y + 9}-12-31` })),
		{ label: t('discover.catalog.older'), from: '', to: '1949-12-31' }
	]);
	const decadeOn = $derived(decades.map((d) => !!(draft.from || draft.to) && status === 'any' && (draft.from || '0000') <= (d.from || '0000') && (draft.to || '9999') >= d.to));
	function decade(i: number) {
		const on = decadeOn.map((v, j) => (j === i ? !v : v));
		const idx = on.flatMap((v, j) => (v ? [j] : []));
		if (!idx.length) { draft.from = ''; draft.to = ''; return; }
		const lo = Math.max(...idx), hi = Math.min(...idx);
		draft.from = decades[lo].from;
		draft.to = decades[hi].to;
	}
	function year(which: 'from' | 'to', raw: string) {
		const y = Math.round(Number(raw));
		if (!raw.trim() || !Number.isFinite(y)) { draft[which] = ''; return; }
		const c = Math.min(Math.max(y, 1900), thisYear + 5);
		draft[which] = which === 'from' ? `${c}-01-01` : `${c}-12-31`;
		if (draft.from && draft.to && draft.from > draft.to) draft[which === 'from' ? 'to' : 'from'] = which === 'from' ? `${c}-12-31` : `${c}-01-01`;
	}
	const yearOf = (d: string) => (d ? d.slice(0, 4) : '');
	const step = (which: 'from' | 'to', by: number) => year(which, String((Number(yearOf(draft[which])) || thisYear) + (yearOf(draft[which]) ? by : 0)));
	// Language (N6): two stacked lists, 3 rows each by default (picked first, then the most common), each with its own search.
	const COMMON_LANG = ['en', 'ja', 'ko', 'es', 'fr', 'de', 'zh', 'hi', 'it', 'pt', 'ru', 'tr'];
	const COMMON_COUNTRY = ['US', 'GB', 'JP', 'KR', 'FR', 'DE', 'CA', 'IN', 'ES', 'IT', 'CN', 'AU'];
	let langQ = $state('');
	let countryQ = $state('');
	const native = (code: string) => { try { return new Intl.DisplayNames([code], { type: 'language' }).of(code) ?? ''; } catch { return ''; } };
	const fold = (v: string) => v.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');
	function listFor<T extends { code: string; name: string }>(all: T[], picked: string[], common: string[], q: string, hay: (x: T) => string): T[] {
		const query = fold(q.trim());
		if (query) return all.filter((x) => fold(hay(x)).includes(query));
		const rank = (c: string) => (picked.includes(c) ? -1 : common.indexOf(c) < 0 ? 99 : common.indexOf(c));
		const sorted = [...all].sort((a, b) => rank(a.code) - rank(b.code));
		return sorted.slice(0, Math.max(3, picked.length));
	}
	const langRows = $derived(listFor(langs.map((l) => ({ ...l, native: native(l.code) })), [...draft.lang, ...draft.nolang], COMMON_LANG, langQ, (l) => `${l.name} ${l.native} ${l.code}`));
	const countryRows = $derived(listFor(countries, draft.origin ? [draft.origin] : [], COMMON_COUNTRY, countryQ, (c) => `${c.name} ${c.code}`));
	const quick = [0, 5, 6, 7, 8, 9];
	const VOTE_STEPS = [0, 100, 500, 1000, 10000];
	const voteAt = $derived(Math.max(0, VOTE_STEPS.findLastIndex((n) => n <= draft.votes)));
	const fmtScore = (n: number) => (n >= 10 ? '10' : n.toFixed(1));
	const half = (n: number) => Math.min(10, Math.max(0, Math.round(n * 2) / 2));
	const scoreRange = $derived(draft.min <= 0 && draft.max >= 10 ? t('discover.catalog.anyScore') : `${fmtScore(draft.min)} – ${fmtScore(draft.max)}`);
	function stepFrom(by: number) { draft.min = Math.min(half(draft.min + by), draft.max); }
	function stepTo(by: number) { draft.max = Math.max(half(draft.max + by), draft.min); }
	const tiles = $derived(genreTilesFor(artType, genres));
	const marks = $derived(Object.fromEntries([...draft.with.map((id) => [id, 'show']), ...draft.without.map((id) => [id, 'hide'])]) as Record<string, 'show' | 'hide'>);

	function genre(id: string) {
		[draft.with, draft.without] = cyclePick(draft.with, draft.without, id);
	}
	function language(code: string) {
		[draft.lang, draft.nolang] = cyclePick(draft.lang, draft.nolang, code, MAX_LANG);
	}
	function lowest(n: number) {
		n = Math.min(10, Math.max(0, n));
		draft.min = n;
		if (draft.max < n) draft.max = 10;
	}
	function apply(f: CatalogFilter) {
		open = false;
		onapply(f);
	}

	const sortName = $derived(sorts.find((s) => s.value === draft.sort)?.label ?? '');
	// The line around the sort's name, which stands out in it.
	const showing = $derived(t('discover.catalog.showingFirst', { sort: '\n' }).split('\n'));
	const genreNote = $derived([draft.with.length ? t('discover.catalog.nOn', { n: draft.with.length }) : '', draft.without.length ? t('discover.catalog.nHidden', { n: draft.without.length }) : ''].filter(Boolean).join(', '));
	const releasedNote = $derived(draft.from || draft.to ? `${draft.from.slice(0, 4) || '…'} – ${draft.to.slice(0, 4) || '…'}` : '');
	const scoreNote = $derived([draft.min > 0 && draft.max < 10 ? `${draft.min}–${draft.max}` : draft.min > 0 ? `${draft.min}+` : draft.max < 10 ? t('discover.catalog.upTo', { max: draft.max }) : '', draft.votes > 0 ? t('discover.catalog.nVotes', { n: draft.votes.toLocaleString(appLocale()) }) : ''].filter(Boolean).join(' · '));
	const scoreOn = $derived(!!scoreNote || draft.rated);
	const scoreRail = $derived(scoreNote || t('discover.catalog.any'));
	const languageNote = $derived([draft.lang.length ? t('discover.catalog.nOn', { n: draft.lang.length }) : '', draft.nolang.length ? t('discover.catalog.nHidden', { n: draft.nolang.length }) : '', draft.origin ? countryName(draft.origin) : ''].filter(Boolean).join(', '));
	const rail = $derived(
		music ? ([{ id: 'genres', icon: 'list', label: t('discover.explore.genres'), note: '', on: false }] as { id: Section; icon: IconName; label: string; note: string; on: boolean }[]) : [
			{ id: 'sort', icon: 'sliders', label: t('mediafiles.sortFilter.sort'), note: sortName, on: draft.sort !== 'popular' },
			...(services > 0 ? [{ id: 'where', icon: 'tv', label: t('discover.catalog.whereToWatch'), note: draft.mine ? t('discover.catalog.onMyServices') : '', on: draft.mine }] : []),
			{ id: 'genres', icon: 'list', label: t('discover.explore.genres'), note: genreNote, on: !!genreNote },
			{ id: 'released', icon: 'calendar', label: t('discover.catalog.released'), note: releasedNote, on: !!releasedNote },
			{ id: 'score', icon: 'star', label: t('mediafiles.sort.score'), note: scoreRail, on: scoreOn },
			{ id: 'language', icon: 'globe', label: t('accounts.language.label'), note: languageNote, on: !!languageNote }
		].filter((r) => !sections || sections.includes(r.id)) as { id: Section; icon: IconName; label: string; note: string; on: boolean }[]
	);

	// Arrow keys move through the rail like tabs.
	function railKeys(e: KeyboardEvent) {
		const k = e.key;
		if (!['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(k)) return;
		const ids = rail.map((r) => r.id);
		const i = ids.indexOf(section);
		const to = k === 'Home' ? 0 : k === 'End' ? ids.length - 1 : (i + (k === 'ArrowDown' || k === 'ArrowRight' ? 1 : -1) + ids.length) % ids.length;
		e.preventDefault();
		section = ids[to];
		(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`#flt-tab-${ids[to]}`)?.focus();
	}
</script>

<Sheet bind:open title={t('discover.catalog.filters')} description={t('discover.catalog.tapHint')} placement="auto" size="lg" hideTitle>
	<div class="filters" data-testid="catalog-filters">
		<div class="head">
			<span class="ttl" aria-hidden="true">{t('discover.catalog.filters')}</span>
			<span class="sp"></span>
			<IconButton icon="x" label={t('ui.sheet.close')} variant="tinted" size="sm" tooltip={false} onclick={() => (open = false)} />
		</div>
		<div class="two">
			<!-- svelte-ignore a11y_interactive_supports_focus -->
			<div class="rail" role="tablist" aria-orientation="vertical" aria-label={t('discover.catalog.filters')} onkeydown={railKeys}>
				{#each rail as r (r.id)}
					<button class="ri" class:cur={section === r.id} class:set={r.on} role="tab" id="flt-tab-{r.id}" aria-selected={section === r.id} aria-controls="flt-pane" tabindex={section === r.id ? 0 : -1} type="button" onclick={() => (section = r.id)}>
						<Icon name={r.icon} size={18} />
						<span class="rt"><b>{r.label}</b>{#if r.note}<em>{r.note}</em>{/if}</span>
						{#if r.on}<i class="dot" aria-hidden="true"></i>{/if}
					</button>
				{/each}
			</div>
			<div class="pane" id="flt-pane" role="tabpanel" aria-labelledby="flt-tab-{section}" tabindex="-1">
				{#if section === 'sort'}
					<h3>{t('discover.catalog.sortBy')}</h3>
					<div class="cards" role="radiogroup" aria-label={t('discover.catalog.sortBy')} data-testid="catalog-sort">
						{#each sortCards as c (c.value)}
							<button type="button" class="cd" class:on={draft.sort === c.value} role="radio" aria-checked={draft.sort === c.value} onclick={() => (draft.sort = c.value)}>
								<span class="ic"><Icon name={c.icon} size={18} /></span>
								<b>{c.label}</b>
								<span class="hn">{c.hint}</span>
							</button>
						{/each}
					</div>
					<p class="pv">{showing[0]}<strong>{sortName.toLocaleLowerCase(appLocale())}</strong>{showing[1]}</p>
				{:else if section === 'where'}
					<h3>{t('discover.catalog.whereToWatch')}</h3>
					<div class="chips"><Chip icon="tv" label={t('discover.catalog.onMyServices')} selected={draft.mine} onclick={() => (draft.mine = !draft.mine)} /></div>
				{:else if section === 'genres'}
					<h3>{t('discover.explore.genres')}</h3>
					{#if music}
						<MusicGenreTiles genres={musicGenres} allHref="" compact fit all={false} onopen={() => (open = false)} />
					{:else}
						<MusicGenreTiles genres={tiles} allHref="" compact fit all={false} {marks} onpick={(k) => k !== null && genre(k)} />
						<p class="hint">{t('discover.catalog.tapHint')}</p>
					{/if}
				{:else if section === 'released'}
					<div class="ph"><h3>{t('discover.catalog.released')}</h3>{#if releasedNote}<em>{releasedNote}</em>{/if}</div>
					{#if !lean}<div>
						<span class="cap">{t('discover.titlePage.status')}</span>
						<div class="seg" role="radiogroup" aria-label={t('discover.titlePage.status')} data-testid="catalog-status">
							{#each statuses as st (st.value)}<button type="button" role="radio" aria-checked={status === st.value} class:on={status === st.value} onclick={() => setStatus(st.value)}>{st.label}</button>{/each}
						</div>
					</div>{/if}
					<div>
						<span class="cap">{t('discover.catalog.decades')}</span>
						<div class="chips">{#each decades as d, i (d.label)}<Chip label={d.label} selected={decadeOn[i]} onclick={() => decade(i)} />{/each}</div>
					</div>
					<div class="fy">
						{#each [['from', t('discover.catalog.from'), 'fromYear'], ['to', t('discover.catalog.to'), 'toYear']] as [w, cap, year_], k (w)}
							{#if k}<span class="dash" aria-hidden="true">–</span>{/if}
							<div class="yc">
								<span class="cap">{cap}</span>
								<div class="st">
									<button type="button" aria-label={t(`discover.catalog.${year_}Earlier`)} onclick={() => step(w as 'from' | 'to', -1)}>−</button>
									<input type="number" inputmode="numeric" min="1900" class:long={t('discover.catalog.any').length > 5} max={thisYear + 5} placeholder={t('discover.catalog.any')} aria-label={t(`discover.catalog.${year_}`)} value={yearOf(draft[w as 'from' | 'to'])} onchange={(e) => year(w as 'from' | 'to', e.currentTarget.value)} />
									<button type="button" aria-label={t(`discover.catalog.${year_}Later`)} onclick={() => step(w as 'from' | 'to', 1)}>+</button>
								</div>
							</div>
						{/each}
					</div>
				{:else if section === 'score'}
					{#if !lean}<div class="tg">
						<div>{t('discover.catalog.hideNoScore')}<em>{t('discover.catalog.hideNoScoreHint')}</em></div>
						<button type="button" class="sw" class:on={draft.rated} role="switch" aria-checked={draft.rated} aria-label={t('discover.catalog.hideNoScore')} data-testid="catalog-rated" onclick={() => (draft.rated = !draft.rated)}></button>
					</div>{/if}
					<div class="sc">
						<div><h4>{t('mediafiles.sort.score')}</h4><div class="src">{t('discover.catalog.scoreHint')}</div></div>
						<div class="val"><strong>{scoreRange}</strong><span>{t('discover.catalog.scoreRangeWord')}</span></div>
						<div class="srow" data-testid="catalog-score-range">
							<div class="stp"><button type="button" aria-label={t('discover.catalog.fromLower')} onclick={() => stepFrom(-0.5)}>−</button><div><small>{t('discover.catalog.from')}</small><strong data-testid="catalog-from">{fmtScore(draft.min)}</strong></div><button type="button" aria-label={t('discover.catalog.fromHigher')} onclick={() => stepFrom(0.5)}>+</button></div>
							<div class="stp"><button type="button" aria-label={t('discover.catalog.toLower')} onclick={() => stepTo(-0.5)}>−</button><div><small>{t('discover.catalog.to')}</small><strong data-testid="catalog-to">{fmtScore(draft.max)}</strong></div><button type="button" aria-label={t('discover.catalog.toHigher')} onclick={() => stepTo(0.5)}>+</button></div>
						</div>
						<div class="cw" role="group" aria-label={t('discover.catalog.minScore')} data-testid="catalog-score">
							{#each quick as n (n)}<button type="button" class="c" class:on={draft.min === n} aria-pressed={draft.min === n} onclick={() => lowest(n)}>{n === 0 ? t('discover.catalog.any') : `${n}+`}</button>{/each}
						</div>
					</div>
					{#if !lean}<div class="sc">
						<div><h4>{t('discover.catalog.minVoters')}</h4><div class="src">{t('discover.catalog.minVotersHint')}</div></div>
						<div class="val"><strong data-testid="catalog-votes-value">{draft.votes === 0 ? t('discover.catalog.any') : `${VOTE_STEPS[voteAt].toLocaleString(appLocale())}+`}</strong>{#if draft.votes > 0}<span>{t('discover.catalog.votes')}</span>{/if}</div>
						<div class="rg" data-testid="catalog-votes">
							<div class="tr"></div><div class="fl" style="width:{voteAt * 25}%"></div><div class="th" style="left:{voteAt * 25}%"></div>
							<input type="range" min="0" max={VOTE_STEPS.length - 1} step="1" value={voteAt} aria-label={t('discover.catalog.minVoters')} aria-valuetext={draft.votes === 0 ? t('discover.catalog.anyVotes') : t('discover.catalog.orMoreVotes', { n: VOTE_STEPS[voteAt].toLocaleString(appLocale()) })} oninput={(e) => (draft.votes = VOTE_STEPS[Number(e.currentTarget.value)])} />
						</div>
						<div class="tk">{#each VOTE_STEPS as n, i (n)}<span class:on={i === voteAt} style="left:{i * 25}%">{n === 0 ? t('discover.catalog.any') : n.toLocaleString(appLocale())}</span>{/each}</div>
					</div>{/if}
				{:else}
					<div class="lg" data-testid="catalog-lang">
						<h3>{t('discover.catalog.originalLanguage')}</h3>
						<label class="se"><Icon name="search" size={16} /><input type="search" placeholder={t('plugins.searchLanguages')} aria-label={t('plugins.searchLanguages')} autocomplete="off" bind:value={langQ} /></label>
						<div class="ls">
							{#each langRows as l (l.code)}
								{@const on = draft.lang.includes(l.code)}
								{@const off = draft.nolang.includes(l.code)}
								<button type="button" class="rw" class:on class:x={off} aria-pressed={on} onclick={() => language(l.code)}>
									<span class="cd2">{l.code.toUpperCase()}</span>
									<span class="nm">{l.name}</span>
									{#if l.native && l.native !== l.name}<span class="nv">{l.native}</span>{/if}
									<span class="ck" class:on class:x={off} aria-hidden="true">{#if on}<Icon name="check" size={14} />{:else if off}<Icon name="x" size={14} />{/if}</span>
								</button>
							{:else}<p class="none">{t('discover.catalog.noLanguage')}</p>{/each}
						</div>
					</div>
					<div class="lg" data-testid="catalog-origin">
						<h3>{t('discover.catalog.originCountry')}</h3>
						<label class="se"><Icon name="search" size={16} /><input type="search" placeholder={t('discover.catalog.searchCountries')} aria-label={t('discover.catalog.searchCountries')} autocomplete="off" bind:value={countryQ} /></label>
						<div class="ls">
							{#each countryRows as c (c.code)}
								{@const on = draft.origin === c.code}
								<button type="button" class="rw" class:on aria-pressed={on} onclick={() => (draft.origin = on ? '' : c.code)}>
									<span class="cd2">{c.code}</span>
									<span class="nm">{c.name}</span>
									<span class="ck" class:on aria-hidden="true">{#if on}<Icon name="check" size={14} />{/if}</span>
								</button>
							{:else}<p class="none">{t('discover.catalog.noCountry')}</p>{/each}
						</div>
					</div>
				{/if}
			</div>
		</div>
	</div>
	{#snippet footer()}
		{#if !music}
		<div class="foot">
			<Button variant="plain" onclick={() => apply(emptyFilter())}>{t('discover.catalog.clearAll')}</Button>
			<Button variant="primary" onclick={() => apply($state.snapshot(draft))}>{t('discover.catalog.showResults')}</Button>
		</div>
		{/if}
	{/snippet}
</Sheet>

<style>
	.filters { display: flex; flex-direction: column; gap: 12px; }
	.head { display: flex; align-items: center; gap: 14px; }
	.ttl { font: var(--t-title3); letter-spacing: var(--t-title3-track); }
	.sp { flex: 1; }
	.two { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 20px; height: min(480px, calc(88dvh - 210px)); min-height: 0; }
	.rail { display: flex; flex-direction: column; gap: 4px; overflow: auto; min-height: 0; }
	.ri { position: relative; display: flex; align-items: center; gap: 10px; width: 100%; padding: 9px 12px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: transparent; color: var(--text-muted); text-align: start; cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.ri :global(svg) { flex: none; }
	.rt { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
	.rt b { font: 600 14px/1.25 var(--font-ui); color: var(--text); }
	.rt em { font: var(--t-footnote); font-style: normal; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ri.cur { background: var(--surface-2); color: var(--text); }
	.ri.set :global(svg) { color: var(--text); }
	.dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--text-muted); }
	@media (hover: hover) { .ri:not(.cur):hover { background: color-mix(in srgb, var(--text) 6%, transparent); color: var(--text); } }
	.pane { overflow: auto; overscroll-behavior: contain; min-width: 0; min-height: 0; padding: 2px 4px 8px 2px; display: flex; flex-direction: column; gap: 16px; scrollbar-width: thin; }
	.pane:focus { outline: none; }
	h3 { font: 600 14px/1.2 var(--font-ui); color: var(--text); }
	.hint { margin: 0; font: var(--t-footnote); color: var(--text-muted); }
	.chips { display: flex; flex-wrap: wrap; gap: 8px; }
	/* Sort cards (S2). */
	.cards { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
	.cd { display: flex; flex-direction: column; align-items: flex-start; gap: 8px; padding: 14px; min-height: 104px; border: 1px solid var(--line); border-radius: calc(12px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text); text-align: start; cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out); }
	.cd .ic { display: grid; place-items: center; width: 32px; height: 32px; border-radius: calc(10px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text-muted); }
	.cd b { font: 600 14px/1.2 var(--font-ui); }
	.cd .hn { font: var(--t-footnote); color: var(--text-muted); line-height: 1.3; }
	.cd.on { background: color-mix(in srgb, var(--text) 8%, var(--surface-2)); border-color: color-mix(in srgb, var(--text) 24%, transparent); }
	.cd.on .ic { background: color-mix(in srgb, var(--text) 10%, transparent); color: var(--text); }
	@media (hover: hover) { .cd:not(.on):hover { background: color-mix(in srgb, var(--text) 6%, var(--surface-2)); } }
	.cd:focus-visible, .rw:focus-visible, .seg button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.pv { margin: 0; padding: 10px 12px; border-radius: calc(10px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 5%, transparent); font: var(--t-footnote); color: var(--text-muted); }
	.pv strong { color: var(--text); font-weight: 600; }
	/* Released (R4): status, decades, years. */
	.ph { display: flex; align-items: baseline; gap: 10px; }
	.ph em { margin-inline-start: auto; font: var(--t-footnote); font-style: normal; color: var(--accent); }
	.cap { display: block; margin-bottom: 8px; font: var(--t-footnote); color: var(--text-muted); }
	.seg { display: flex; gap: 2px; padding: 3px; border: 1px solid var(--line); border-radius: calc(12px * var(--radius-scale, 1)); background: var(--surface-2); }
	.seg button { flex: 1; min-width: 0; padding: 0 6px; overflow: hidden; text-overflow: ellipsis; height: 32px; border: 0; border-radius: calc(9px * var(--radius-scale, 1)); background: transparent; color: var(--text-muted); font: 500 13px/1 var(--font-ui); white-space: nowrap; cursor: pointer; }
	.seg button.on { background: color-mix(in srgb, var(--text) 14%, transparent); color: var(--text); font-weight: 600; }
	.fy { display: flex; align-items: flex-end; gap: 12px; }
	.fy .yc { flex: 1; min-width: 0; }
	.fy .dash { padding-bottom: 12px; color: var(--text-muted); }
	.st { display: flex; align-items: center; height: 44px; border: 1px solid var(--line); border-radius: calc(12px * var(--radius-scale, 1)); background: var(--surface-2); overflow: hidden; }
	.st button { flex: none; width: 40px; height: 100%; border: 0; background: color-mix(in srgb, var(--text) 4%, transparent); color: var(--text-2); font-size: 18px; cursor: pointer; }
	.st input { flex: 1; min-width: 0; height: 100%; padding: 0; border: 0; background: transparent; color: var(--text); text-align: center; font: 600 18px/1 var(--font-ui); font-variant-numeric: tabular-nums; -moz-appearance: textfield; appearance: textfield; }
	.st input { text-overflow: ellipsis; }
	.st input.long::placeholder { font-size: 12px; }
	.st input::-webkit-outer-spin-button, .st input::-webkit-inner-spin-button { -webkit-appearance: none; margin: 0; }
	.st input::placeholder { color: var(--text-muted); font-weight: 500; }
	.st input:focus { outline: none; }
	/* Language (N6): two matching lists, stacked. */
	.lg { display: flex; flex-direction: column; gap: 8px; }
	.se { flex-direction: row; align-items: center; gap: 8px; height: 38px; padding: 0 12px; border: 1px solid var(--line); border-radius: calc(10px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text-muted); }
	.se input { flex: 1; height: 100%; padding: 0; border: 0; background: transparent; color: var(--text); font: 400 14px/1 var(--font-ui); }
	.se input:focus { outline: none; }
	.se:focus-within { border-color: color-mix(in srgb, var(--text) 35%, transparent); }
	.ls { display: flex; flex-direction: column; max-height: 190px; overflow: auto; overscroll-behavior: contain; border: 1px solid var(--line); border-radius: calc(10px * var(--radius-scale, 1)); scrollbar-width: thin; }
	.rw { display: flex; align-items: center; gap: 10px; flex: none; width: 100%; height: 38px; padding: 0 12px; border: 0; border-bottom: 1px solid color-mix(in srgb, var(--text) 6%, transparent); background: transparent; color: var(--text-2); font: 400 13px/1 var(--font-ui); text-align: start; cursor: pointer; }
	.rw:last-child { border-bottom: 0; }
	.rw .cd2 { flex: none; width: 26px; font: 600 11px/1 var(--font-ui); color: var(--text-muted); letter-spacing: .04em; }
	.rw .nm { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.rw .nv { flex: none; font: var(--t-footnote); color: var(--text-muted); }
	.rw.on { background: var(--accent-soft); color: var(--text); }
	.rw.x { color: var(--text-muted); }
	.rw.x .nm { text-decoration: line-through; }
	.ck { flex: none; display: grid; place-items: center; width: 22px; height: 22px; border: 1px solid color-mix(in srgb, var(--text) 18%, transparent); border-radius: 7px; }
	.ck.on { background: var(--accent); border-color: var(--accent); color: #fff; }
	.ck.x { color: var(--text-2); }
	@media (hover: hover) { .rw:not(.on):hover { background: color-mix(in srgb, var(--text) 5%, transparent); } }
	.none { margin: 0; padding: 12px; font: var(--t-footnote); color: var(--text-muted); }
	label { display: flex; flex-direction: column; gap: 6px; font: var(--t-footnote); color: var(--text-2); min-width: 0; }
	input { min-width: 0; width: 100%; }
	/* Score: the number first, then the slider and the quick picks. */
	.tg { display: flex; align-items: center; gap: 12px; padding: 9px 14px; border-radius: calc(12px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 4%, transparent); border: 1px solid var(--line); font: 13px/1.3 var(--font-ui); color: var(--text); }
	.tg div { flex: 1; min-width: 0; }
	.tg em { display: block; font-style: normal; font: var(--t-footnote); color: var(--text-muted); margin-top: 1px; }
	.sw { position: relative; flex: none; width: 40px; height: 24px; padding: 0; border: 0; border-radius: 999px; background: color-mix(in srgb, var(--text) 16%, transparent); cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out); }
	.sw::after { content: ''; position: absolute; top: 3px; left: 3px; width: 18px; height: 18px; border-radius: 50%; background: #d4d4d8; transition: transform var(--dur-fast) var(--ease-out); }
	.sw.on { background: var(--text); }
	.sw.on::after { transform: translateX(16px); background: var(--bg); }
	.sw:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.sc { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
	.sc h4 { margin: 0; font: 600 15px/1.3 var(--font-ui); color: var(--text); }
	.src { margin-top: 2px; font: 400 13px/1.35 var(--font-ui); color: var(--text-muted); }
	.val { display: flex; align-items: baseline; gap: 8px; line-height: 1.2; }
	.val strong { font: 600 20px/1.2 var(--font-ui); color: var(--text); font-variant-numeric: tabular-nums; }
	.val span { font: 400 13px/1.2 var(--font-ui); color: var(--text-muted); }
	.srow { display: flex; gap: 10px; }
	.stp { display: flex; align-items: center; gap: 6px; flex: 1; min-width: 0; padding: 6px; border: 1px solid var(--line); border-radius: calc(12px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 4%, transparent); }
	.stp > div { flex: 1; min-width: 0; text-align: center; }
	.stp small { display: block; font: 400 12px/1.3 var(--font-ui); color: var(--text-muted); }
	.stp strong { font: 600 17px/1.2 var(--font-ui); color: var(--text); font-variant-numeric: tabular-nums; }
	.stp button { flex: none; display: flex; align-items: center; justify-content: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 7%, transparent); color: var(--text-2); font-size: 18px; cursor: pointer; }
	.stp button:focus-visible, .c:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.cw { display: flex; flex-wrap: wrap; gap: 8px; }
	.c { display: inline-flex; align-items: center; height: 32px; padding: 0 14px; border: 1px solid color-mix(in srgb, var(--text) 8%, transparent); border-radius: var(--r-btn); background: color-mix(in srgb, var(--text) 4%, transparent); color: var(--text-2); font: 400 13px/1 var(--font-ui); white-space: nowrap; cursor: pointer; }
	.c.on { background: var(--text); border-color: var(--text); color: var(--bg); font-weight: 600; }
	.rg { position: relative; height: 22px; margin: 2px 26px 0 11px; }
	.rg .tr { position: absolute; left: 0; right: 0; top: 9px; height: 4px; border-radius: 4px; background: color-mix(in srgb, var(--text) 11%, transparent); }
	.rg .fl { position: absolute; left: 0; top: 9px; height: 4px; border-radius: 4px; background: var(--text); }
	.rg .th { position: absolute; top: 0; width: 22px; height: 22px; margin-inline-start: -11px; border-radius: 50%; background: var(--bg); border: 2px solid var(--text); box-shadow: 0 1px 4px #0006; pointer-events: none; }
	.rg input { position: absolute; left: -11px; width: calc(100% + 22px); top: 0; height: 22px; margin: 0; padding: 0; background: transparent; opacity: 0; cursor: pointer; }
	.rg:has(input:focus-visible) .th { box-shadow: var(--focus-ring); }
	.tk { position: relative; height: 18px; margin: 0 26px 0 11px; font: 400 13px/1.2 var(--font-ui); color: var(--text-muted); }
	.tk span { position: absolute; top: 0; transform: translateX(-50%); white-space: nowrap; }
	/* The first word may be long ("Cualquiera"): it starts under the thumb's edge instead of being cut off. */
	.tk span:first-child { transform: translateX(max(-50%, -12px)); }
	.tk .on { color: var(--text); font-weight: 600; }
	.foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex: 1; }
	/* A phone: the rail turns into a row of tabs above the section; the section scrolls, the footer stays. */
	@media (max-width: 767px) {
		.two { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); gap: 12px; height: min(56dvh, 460px); }
		.rail { flex-direction: row; gap: 4px; overflow-x: auto; overflow-y: hidden; scrollbar-width: none; padding-bottom: 2px; }
		.ri { width: auto; flex: none; padding: 0 10px; gap: 6px; min-height: 40px; border-radius: calc(10px * var(--radius-scale, 1)); }
		.ri :global(svg), .rt em { display: none; }
		.dot { width: 6px; height: 6px; }
		.tg em, .src { display: none; }
		.head { gap: 10px; }
		.cards { grid-template-columns: minmax(0, 1fr); }
		.cd { flex-direction: row; align-items: center; min-height: 0; padding: 12px; gap: 12px; flex-wrap: wrap; }
		.cd b { flex: 1; }
		.cd .hn { flex-basis: 100%; padding-inline-start: 44px; margin-top: -6px; }
	}
</style>
