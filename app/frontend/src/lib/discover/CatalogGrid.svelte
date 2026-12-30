<script lang="ts" module>
	import type { ExploreCard } from '#lib/ui/title-cards.ts';
	/** The pages already read, so Back from a title finds the grid where it was. */
	let kept: { path: string; at: number; cards: ExploreCard[]; next: number } | null = null;
</script>

<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import PosterCard from '#lib/ui/PosterCard.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import { SkCard } from '#lib/ui/sk/index.ts';
	import { cardAction, cardTmdb, discoverCard, followsByTmdb, ownedMark, ownedTitle, type ProviderItem } from '#lib/ui/title-cards.ts';
	import { api } from '#lib/core/api.ts';
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { catalogPath, emptyFilter, type CatalogFilter } from './catalog.ts';
	import { countryName, langName } from './title-words.ts';
	import type { Genre } from './genres.ts';

	/** What the page knows about a card: its live state, where it opens and what this person may do with it. */
	interface Cards {
		live: (c: ExploreCard) => ExploreCard;
		href: (c: ExploreCard) => string | undefined;
		may: { manage: boolean; ask: boolean };
		owned: Parameters<typeof ownedTitle>[1];
		who: Parameters<typeof ownedMark>[2];
		busy: (c: ExploreCard) => boolean;
		quick: (c: ExploreCard, act: 'add' | 'ask') => void;
	}

	let { type, filter, genres, onchange, page, services, restore, onrestored }: { type: string; filter: CatalogFilter; genres: Genre[]; onchange: (f: CatalogFilter) => void; page: Cards; services: { ids: number[]; region: string }; restore?: number; onrestored?: () => void } = $props();

	let cards = $state<ExploreCard[]>([]);
	/** The page to ask for, 0 at the end. */
	let next = $state(1);
	let busy = $state(false);
	let failed = $state(false);
	let ask = 0;
	let sentinel = $state<HTMLElement>();
	/** Rows off screen are left undrawn, but only once every card has been drawn: an undrawn one counts with a guessed height, and Back would land on the wrong row. */
	let skip = $state(false);
	const path = $derived(catalogPath(type, filter, 1, services));

	async function more() {
		if (busy || !next) return;
		busy = true;
		failed = false;
		const n = ask;
		try {
			const a = await api.get<{ items: ProviderItem[]; next: number }>(catalogPath(type, filter, next, services));
			if (n !== ask) return;
			const have = new Set(cards.map((c) => c.key));
			cards = [...cards, ...a.items.map((d) => discoverCard(d, 'catalog')).filter((c) => !have.has(c.key))];
			next = a.next;
			kept = { path, at: Date.now(), cards: $state.snapshot(cards) as ExploreCard[], next };
			loaded();
		} catch {
			if (n === ask) failed = true;
		} finally {
			if (n === ask) busy = false;
		}
		// Still close to the end (a tall screen, or a page the filters thinned out): the next one too.
		requestAnimationFrame(() => {
			if (n === ask && !failed && sentinel && sentinel.getBoundingClientRect().top < innerHeight * 2) void more();
		});
	}

	/** Back from a title: the scroll returns once the pages are in. */
	function loaded() {
		const y = restore;
		if (y !== undefined) {
			onrestored?.();
			void tick().then(() => scrollTo({ top: y, behavior: 'instant' }));
		}
		if (!skip) void tick().then(() => requestAnimationFrame(() => requestAnimationFrame(() => (skip = true))));
	}

	// A new tab or filter starts over.
	$effect(() => {
		const p = path;
		untrack(() => {
			ask++;
			busy = false;
			failed = false;
			skip = false;
			if (kept?.path === p && Date.now() - kept.at < 600_000) {
				({ cards, next } = kept);
				loaded();
				return;
			}
			cards = [];
			next = 1;
			void more();
		});
	});

	onMount(() => {
		const io = new IntersectionObserver(([e]) => e.isIntersecting && !failed && void more(), { rootMargin: '100% 0px' });
		if (sentinel) io.observe(sentinel);
		return () => {
			ask++;
			io.disconnect();
		};
	});

	const genreName = (id: string) => genres.find((g) => String(g.id) === id)?.name ?? id;
	const without = (l: string[], v: string) => l.filter((x) => x !== v);
	/** One chip per pick; its x takes just that pick away. */
	const picks = $derived.by(() => {
		const f = filter;
		const none = emptyFilter();
		const out: { key: string; label: string; excluded?: boolean; next: CatalogFilter }[] = [];
		if (f.mine) out.push({ key: 'mine', label: t('discover.catalog.onMyServices'), next: { ...f, mine: false } });
		if (f.sort !== 'popular') out.push({ key: 'sort', label: f.sort === 'score' ? t('discover.catalog.topScored') : t('discover.catalog.newest'), next: { ...f, sort: none.sort } });
		for (const id of f.with) out.push({ key: `g${id}`, label: genreName(id), next: { ...f, with: without(f.with, id) } });
		for (const id of f.without) out.push({ key: `x${id}`, label: genreName(id), excluded: true, next: { ...f, without: without(f.without, id) } });
		if (f.from) out.push({ key: 'from', label: t('discover.catalog.fromValue', { value: f.from }), next: { ...f, from: '' } });
		if (f.to) out.push({ key: 'to', label: t('discover.catalog.toValue', { value: f.to }), next: { ...f, to: '' } });
		if (f.min > 0 || f.max < 10) out.push({ key: 'score', label: t('discover.catalog.scoreRange', { min: f.min, max: f.max }), next: { ...f, min: 0, max: 10 } });
		if (f.votes > 0) out.push({ key: 'votes', label: t('discover.catalog.nVotes', { n: f.votes.toLocaleString(appLocale()) }), next: { ...f, votes: 0 } });
		if (f.rated) out.push({ key: 'rated', label: t('discover.catalog.scoredOnly'), next: { ...f, rated: false } });
		for (const l of f.lang) out.push({ key: `l${l}`, label: langName(l), next: { ...f, lang: without(f.lang, l) } });
		for (const l of f.nolang) out.push({ key: `n${l}`, label: langName(l), excluded: true, next: { ...f, nolang: without(f.nolang, l) } });
		if (f.origin) out.push({ key: 'origin', label: countryName(f.origin), next: { ...f, origin: '' } });
		return out;
	});
</script>

<div class="catalog" data-testid="catalog">
	<div class="picks">
		{#each picks as p (p.key)}
			<Chip label={p.label} excluded={p.excluded} onremove={() => onchange(p.next)} />
		{/each}
		<Button variant="plain" size="sm" onclick={() => onchange(emptyFilter())}>{t('discover.catalog.clearAll')}</Button>
	</div>
	<ul class="grid" class:skip aria-busy={busy}>
		{#each cards as raw (raw.key)}
			{@const c = page.live(raw)}
			{@const act = cardAction(c, page.may)}
			<li>
				<PosterCard title={c.name} href={page.href(c)} image={c.image} kind={c.kind} subtitle={c.subtitle} badges={c.badges} typed row="catalog" owned={ownedMark(c, ownedTitle(c, page.owned), page.who)} fresh={c.fresh} actionOnHover
					preview={cardTmdb(c) && (c.kind === 'movie' || c.kind === 'show') ? { kind: c.kind, tmdb: cardTmdb(c), year: c.year, titleId: c.titleId } : undefined} followTmdb={followsByTmdb(c)}>
					{#snippet action()}
						{#if act && cardTmdb(c)}<IconButton icon="plus" label={act === 'add' ? t('discover.explore.add', { name: c.name }) : t('discover.explore.askFor', { name: c.name })} variant="glass" size="lg" aria-haspopup="dialog" aria-busy={page.busy(c) || undefined} onclick={() => page.quick(c, act)} />{/if}
					{/snippet}
				</PosterCard>
			</li>
		{/each}
		{#if busy}{#each Array.from({ length: cards.length ? 6 : 18 }, (_, i) => i) as i (i)}<li aria-hidden="true"><SkCard /></li>{/each}{/if}
	</ul>
	{#if failed}
		<LoadError hasData={cards.length > 0} message={t('discover.explore.couldNotLoadThis')} onretry={more} {busy} />
	{:else if !busy && !next && !cards.length}
		<EmptyState icon="compass" title={t('discover.catalog.nothingMatches')} text={t('discover.catalog.tryFewer')} />
	{/if}
	<div class="sentinel" bind:this={sentinel} aria-hidden="true"></div>
</div>

<style>
	.catalog { display: flex; flex-direction: column; gap: 18px; min-width: 0; }
	.picks { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 8px; }
	.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(var(--explore-item, 168px), 1fr)); gap: 22px 14px; margin: 0; padding: 0; list-style: none; }
	/* The 4 px are for the keyboard ring: Safari cuts at the edge of the box and has no overflow-clip-margin. */
	.grid > li { margin: -4px; padding: 4px; contain-intrinsic-size: auto 260px auto 360px; overflow-clip-margin: 24px; }
	.grid.skip > li { content-visibility: auto; }
	li { min-width: 0; }
	.sentinel { height: 1px; }
	@media (max-width: 767px) { .grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 8px; } }
</style>
