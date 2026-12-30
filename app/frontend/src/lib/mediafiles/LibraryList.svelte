<script lang="ts">
	import PersonText from '#lib/ui/PersonText.svelte';
	import { personText } from '#lib/core/plain.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { onMount, tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import Button from '#lib/ui/Button.svelte';
	import CollectionMissing from './CollectionMissing.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import PageLoader from '#lib/ui/PageLoader.svelte';
	import Poster from '#lib/ui/Poster.svelte';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import StatusPill from '#lib/ui/StatusPill.svelte';
	import { bannerHeight, bannerRatio, bannerWidth, posterMinFor, posterRatio, posterSrc, squarePhoneMin, type Density } from '#lib/ui/library-art.ts';
	import { audienceStatus } from '#lib/ui/title-status.ts';
	import { api } from '../core/api.ts';
	import { date } from '../core/format.ts';
	import { reducedMotion } from '../core/motion.ts';
	import { plainReason } from '../core/plain.ts';
	import { to } from '../core/paths.ts';
	import { session } from '../core/session.svelte.ts';
	import { views } from '../core/views.svelte.ts';
	import { DUR, EASE } from '../core/transitions.ts';
	import type { EpisodeView, TitleView } from '../core/types.ts';
	import BannerArt from './BannerArt.svelte';
	import LibraryLetterRail from './LibraryLetterRail.svelte';
	import LibraryPoster from './LibraryPoster.svelte';
	import WatchedMark from './WatchedMark.svelte';
	import { titleWatched, watchedWords } from './watched.ts';
	import { refreshWatched, watchedNow } from './watched.svelte.ts';
	import { emptyAdds, exceptionChip, firstOfLetter, letterOf, letters, missingEpisodes, posterStatus, type AddKind } from './library.ts';
	import { keepLook, keepWords, libraryState } from './library-state.ts';
	import KeepBell from './KeepBell.svelte';
	import { partOff } from './parts.svelte.ts';
	import { buildEntries, buildEntryIndexes, cell, cellTitle, colPx, drawRange, grow, heightAction, holdFocus, isProgressCol, lineTops, placeKeeper, posterCols, posterRowGuess, posterRowKey, posterExtra, posterFacts, requestedBy, RowHeights, rowCell, scoreText, shrink, tone, type Entry } from './library-view.ts';
	import { needsAttention, barOf, flipFrom, posterNote, posterYear } from './poster.ts';
	import { columnSort, columnsFor, fitColumns, rowTitleFloor, progressOf, sortName, sortsFor, tableMinWidth, type Column } from './table.ts';
	import { artName, slotKind } from './title-page.ts';
	import { boxWidth } from '#lib/ui/box-width.ts';
	import { t as tr } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LibraryListProps as Props } from './library-list.ts';

	// The empty Library's add buttons, named for the kind each one adds.
	const addWords = $derived<Record<AddKind, string>>({ movie: tr('mediafiles.list.addMovie'), show: tr('mediafiles.list.addShow'), artist: tr('mediafiles.list.addArtist') });
	let { pages, loadMovieOffset, titles, shown, loaded, error, view, kind, libKind, filter, sort, grouped, missing = 'off', missingOfSet = () => undefined, keepOf = () => undefined, setKeepSet, flow, kindTitle, q, filtersOn, who, canManage, selecting, picked, lastOpenedId, chosenCols, density, posterSize, posterDetail, posterDates = false, seriesOfTitle, seriesName, phone, listWidth = $bindable(), cutIds = $bindable([]), gridEl = $bindable(), listEl = $bindable(), progressText, artistHref, episodeLabel, retryLoad, clearFilters, togglePick, startSelecting, setSort, searchTitles, setKeep, refreshTitle }: Props = $props();
	const kindLabel = (k: string) => tr(`mediafiles.kindCap.${k}`);

	// The banner sits inset in the sheet (8px from its edge, 6px above and below).
	const ART_INSET = 8;
	const ART_GAP = 12;
	const bannerFloor: Record<Density, number> = { large: 340, comfortable: 260, compact: 180 };
	const wantW = $derived(bannerWidth(listWidth, density));
	let touchActs = $state(0);
	$effect(() => {
		touchActs = canManage && typeof matchMedia === 'function' && matchMedia('(hover: none)').matches ? 132 : 0;
	});
	const colsNeed = (cols: Column[]) => tableMinWidth(['0px', '28px', '180px', ...cols.map((c) => c.width)], 16, 20 + touchActs) + ART_INSET;
	// The table never needs a sideways scroll: the banner gives way first (down to its floor), then the last columns step out until the rest fits.
	const shownCols = $derived.by(() => {
		if (phone || kind === 'all') return chosenCols;
		let out = chosenCols;
		while (out.length > 0 && colsNeed(out) + Math.min(wantW, bannerFloor[density]) > listWidth) out = out.slice(0, -1);
		return out;
	});
	const hiddenCols = $derived(chosenCols.length - shownCols.length);
	// Rows: the same fit rule as Table. Chosen columns keep their order (Status is an ordinary column; the kept bell has its own, after the title), each at its own width; what does not fit is cut from the end and counted in a "+N" mark. The hover buttons float over the row's end, so only a slim margin is kept for them.
	const actsW = $derived(12 + (touchActs ? 48 : 0));
	const factCols = $derived(chosenCols.filter((c) => c.id !== 'status'));
	const rowStatus = $derived(kind === 'all' || chosenCols.some((c) => c.id === 'status'));
	// All mixes kinds, so its rows show the status, and the score only while sorted by it.
	const rowPool = $derived(kind === 'all' ? [columnsFor('movie')[0], ...factCols.filter((c) => c.id === 'score' && sort.key === 'score')] : chosenCols);
	const sortedCol = $derived(rowPool.find((c) => columnSort[c.id] === sort.key)?.id);
	const fitRows = (title: number) => {
		const fit = (mark: number) => fitColumns(rowPool, listWidth - 10 - 52 - title - 26 - actsW - 12 * 3 - (selecting ? 28 + 12 : 0) - mark, colPx, 12, sortedCol);
		return fit(0).cut.length ? fit(28 + 12) : fit(0);
	};
	const rowTitle = $derived(rowStatus ? rowTitleFloor((w) => fitRows(w).shown.some((c) => c.id === 'status')) : 190);
	const rowFit = $derived(fitRows(rowTitle)), rowCols = $derived(rowFit.shown);
	const rowCut = $derived(rowFit.cut.length);
	const factsTpl = $derived([...rowCols.map((c) => `${colPx(c)}px`), ...(rowCut ? ['28px'] : [])].join(' ') || '0px');
	$effect(() => {
		const ids = phone || kind === 'all' ? [] : (view === 'rows' ? rowFit.cut : view === 'table' ? chosenCols.slice(shownCols.length) : []).map((c) => c.id);
		if (ids.join() !== cutIds.join()) cutIds = ids;
	});
	const bannerW = $derived(listWidth < 640 ? wantW : Math.round(Math.max(Math.min(wantW, bannerFloor[density]), Math.min(wantW, listWidth - colsNeed(kind === 'all' ? [] : shownCols)))));
	/** A row's height for its title's kind: the banner plus its inset (Music rows are taller). */
	const rowH = (k: string) => bannerHeight(bannerW, k) + ART_GAP;
	// Music's square art packs a little tighter; the All view keeps the 2:3 columns.
	const gridMin = $derived(posterMinFor(posterSize, kind === 'artist' ? 'artist' : 'movie'));
	// Banners: each column keeps its width as a floor and takes a share of any spare room in proportion to it (the title's 180px floor makes its 2fr), so the columns spread across the row together.
	const flexWidth = (c: Column) => (/^\d+px$/.test(c.width) ? `minmax(${c.width}, ${parseInt(c.width, 10) / 90}fr)` : c.width);
	const colWidths = $derived([`${bannerW}px`, '28px', 'minmax(180px, 2fr)', ...(kind === 'all' ? [] : shownCols.map(flexWidth))]);
	const gridCols = $derived(colWidths.join(' '));
	// One width for every row (header included), so columns line up.
	const tableMin = $derived(tableMinWidth(colWidths));

	const entries = $derived(pages ? pages.entries.filter(e => {
		if (e.type !== 'head' || missing !== 'only') return true;
		const m = missingOfSet(e.id); return !m || m.unread || m.parts.length > 0;
	}).map(e => e.type === 'head' && !e.id ? { ...e, name: tr('mediafiles.view.noCollection') } : e) : buildEntries(shown, grouped, seriesOfTitle, seriesName, missing === 'only', (id) => { const m = missingOfSet(id); return !m || m.unread || m.parts.length > 0; }));
	const rowEntries = $derived(entries.filter((e): e is Extract<Entry, { type: 'row' }> => e.type === 'row'));
	const idx = $derived(buildEntryIndexes(entries, shown));
	/** The movie series a title is in, as its column prints it. */
	const seriesOf = (t: TitleView) => {
		const id = seriesOfTitle.get(t.id);
		return id ? seriesName(id) : '';
	};

	// Posters are laid out in whole rows, so they are drawn a row at a time near the screen, like the other views' rows.
	let vw = $state(typeof window === 'undefined' ? 1280 : window.innerWidth);
	const narrow = $derived(vw < 640);
	const gapX = $derived(narrow ? 12 : 18);
	const gapY = $derived(narrow ? 18 : 26);
	const cols = $derived(posterCols(listWidth, narrow ? (kind === 'artist' ? squarePhoneMin[posterSize] : gridMin * 0.66) : gridMin, gapX));
	const lines = (t: TitleView) => (posterDetail !== 'title' && who === 'staff' && needsAttention(libraryState(t)) ? 1 : 0) + (posterDetail === 'full' && posterExtra(t) ? 1 : 0) + (posterNote(t, posterDates) ? 1 : 0);
	// The grid's own width, to the fraction of a pixel (the list's width is rounded), so a guess matches the drawn row.
	let gridW = $state(0);
	const cardRows = $derived.by(() => {
		if (view !== 'posters') return [];
		const colW = ((Math.abs(gridW - listWidth) < 1 ? gridW : listWidth) - (cols - 1) * gapX) / cols;
		const out: { key: string; guess: number }[] = [];
		for (let i = 0; i < shown.length; i += cols) {
			const row = shown.slice(i, i + cols);
			const guess = posterRowGuess(row.map((t) => ({ square: t.kind === 'artist', lines: lines(t) })), colW, gapY);
			out.push({ key: posterRowKey(cols, posterDetail, guess, row[0].id), guess });
		}
		return out;
	});

	let scrollY = $state(0);
	let viewH = $state(900);
	let listTop = $state(0);
	// Measured heights sit in a plain map with one change count, so laying out a long list reads one signal, not one per row.
	let heightsRev = $state(0);
	const heights = new RowHeights(() => heightsRev++);
	// A row's height belongs to the view it was measured in: start over when the view changes.
	let heightsView = untrack(() => view);
	$effect(() => {
		if (view !== heightsView) {
			heightsView = view;
			untrack(() => heights.clear());
		}
	});
	/** Height guess for a row not yet measured, from its kind's banner shape. */
	const guessFor = (k: string) => (view === 'rows' ? (phone ? 60 : 54) : view === 'overview' ? 168 : phone ? Math.round((listWidth - 24) / bannerRatio(k)) + 92 : rowH(k));
	// The walk reads no title and follows the view's shape only, as it runs again whenever a row is measured.
	const offsets = $derived.by(() => {
		const [rows, list, posters] = [cardRows, entries, view === 'posters', heightsRev, phone, listWidth, bannerW];
		return untrack(() => (posters ? lineTops(rows, heights, (r) => r.guess) : lineTops(list, heights, (e) => (e.type === 'head' ? 52 : guessFor(e.kind)), (e) => (e.type === 'head' ? 'head' : e.kind))));
	});
	const perEntry = $derived(view === 'posters' ? (cardRows[0]?.guess ?? 240) / cols : guessFor('movie'));
	let positioning = $state(false);
	const beforePage = $derived((pages?.start ?? 0) * perEntry);
	const afterPage = $derived(pages?.page ? Math.max(0, pages.page.entry_total - pages.start - pages.entries.length) * perEntry : 0);
	const virtual = $derived((pages?.page?.entry_total ?? (view === 'posters' ? shown.length : entries.length)) > 80);
	$effect(() => {
		if (positioning || !pages?.page || !loaded || error || !loadMovieOffset) return;
		const localTop = scrollY - listTop - beforePage;
		const end = offsets[offsets.length - 1] ?? 0;
		const next = pages.start + pages.entries.length;
		const total = pages.page.entry_total;
		let target: number | undefined;
		if (afterPage > 0 && localTop + viewH > end - 500) {
			target = Math.min(total - 1, next + Math.floor(Math.max(0, localTop - end) / perEntry));
		} else if (beforePage > 0 && localTop < 500) {
			target = Math.max(0, pages.start - 1 - Math.floor(Math.max(0, -localTop) / perEntry));
		}
		if (target !== undefined) { const offset = Math.floor(target / 96) * 96; untrack(() => void loadMovieOffset?.(offset)); }
	});
	const range = $derived(virtual ? drawRange(offsets, scrollY - listTop - beforePage, viewH) : { start: 0, end: offsets.length - 1 });
	const slice = $derived(entries.slice(range.start, range.end));
	const cards = $derived(view === 'posters' ? shown.slice(range.start * cols, range.end * cols) : []);
	// Each drawn poster row keeps its real height (the grid's own row size and the gap), so the rows around it sit right.
	function measureCards() {
		if (view !== 'posters' || !gridEl) return;
		const w = gridEl.getBoundingClientRect().width;
		if (Math.abs(w - gridW) > 0.01) gridW = w;
		else keeper.mark();
		// Rows measured at other widths or details are guessed again; drop them once they pile up.
		if (heights.size > cardRows.length * 3) { const keep = new Set(cardRows.map((r) => r.key)); for (const k of [...heights.keys()]) if (!keep.has(k)) heights.delete(k); }
		getComputedStyle(gridEl).gridTemplateRows.split(' ').forEach((v, r) => {
			const key = cardRows[range.start + r]?.key;
			const h = parseFloat(v) + gapY;
			if (key && h > gapY && Math.abs((heights.get(key) ?? 0) - h) > 0.01) heights.set(key, h);
		});
	}
	$effect(() => {
		cards; posterDetail;
		untrack(measureCards);
	});
	// The first title on screen stays where it was when the rows change shape (columns, size, details, a live update above it).
	const keeper = placeKeeper(() => (view === 'posters' ? gridEl : undefined), (p) => {
		const i = idx.shownById.get(p.id) ?? -1;
		return i < 0 || Math.abs(i - p.at) > cols ? null : listTop + beforePage + offsets[Math.floor(i / cols)] - window.scrollY;
	});
	$effect.pre(() => { void cardRows; untrack(keeper.note); });
	$effect(() => { void cardRows; untrack(keeper.keep); });
	$effect.pre(() => { void cards; untrack(() => holdFocus(gridEl, cards)); });
	const seenIds = new Set<number>();
	// Cards glide to their new places when the order changes (a sort, a filter, a live update), not while scrolling.
	let wasAt = new Map<string, DOMRect>();
	$effect.pre(() => {
		shown;
		untrack(() => (wasAt = gridEl && !reducedMotion() ? new Map([...gridEl.children].map((el) => [(el as HTMLElement).dataset.titleId ?? '', el.getBoundingClientRect()])) : new Map()));
	});
	$effect(() => {
		shown;
		untrack(() => {
			for (const el of gridEl && wasAt.size ? (gridEl.children as HTMLCollectionOf<HTMLElement>) : []) {
				const a = wasAt.get(el.dataset.titleId ?? '');
				const from = a && flipFrom(a, el.getBoundingClientRect());
				if (from) el.animate([{ transform: from, transformOrigin: '0 0' }, { transform: 'none', transformOrigin: '0 0' }], { duration: DUR.base, easing: EASE.out });
			}
			wasAt = new Map();
		});
	});
	$effect(() => {
		if (!gridEl) return;
		const ro = new ResizeObserver(() => untrack(measureCards));
		ro.observe(gridEl);
		return () => ro.disconnect();
	});
	const measure = heightAction(heights);
	function readTop() {
		const el = view === 'posters' ? gridEl : listEl;
		if (el) listTop = el.getBoundingClientRect().top + window.scrollY;
	}
	$effect(() => {
		listEl;
		gridEl;
		view;
		void tick().then(readTop);
	});

	let active = $state(0);
	async function focusRow(i: number) {
		const n = rowEntries.length;
		if (!n) return;
		active = Math.max(0, Math.min(n - 1, i));
		const key = rowEntries[active].key;
		let el = listEl?.querySelector<HTMLElement>(`[data-key="${key}"]`);
		if (!el) {
			const at = idx.entryByKey.get(key) ?? -1;
			window.scrollTo({ top: listTop + beforePage + offsets[at] - 120, behavior: 'instant' });
			scrollY = window.scrollY;
			await tick();
			el = listEl?.querySelector<HTMLElement>(`[data-key="${key}"]`);
		}
		el?.focus({ preventScroll: false });
		el?.scrollIntoView({ block: 'nearest' });
	}
	async function focusEnd(end: boolean) {
		if (pages?.page) {
			positioning = true;
			const target = end ? pages.page.entry_total - 1 : 0;
			if (target < pages.start || target >= pages.start + pages.entries.length) {
				await loadMovieOffset?.(Math.floor(target / 96) * 96);
				await tick();
			}
		}
		await focusRow(end ? rowEntries.length - 1 : 0);
		positioning = false;
	}
	function rowKey(e: KeyboardEvent, t: TitleView) {
		if (e.target !== e.currentTarget) return;
		const i = idx.rowById.get(t.id) ?? -1;
		if (e.key === 'ArrowDown') { e.preventDefault(); void focusRow(i + 1); }
		else if (e.key === 'ArrowUp') { e.preventDefault(); void focusRow(i - 1); }
		else if (e.key === 'Home') { e.preventDefault(); void focusEnd(false); }
		else if (e.key === 'End') { e.preventDefault(); void focusEnd(true); }
		else if (e.key === ' ' && canManage) {
			e.preventDefault();
			if (!selecting) startSelecting(t.id);
			else togglePick(t.id);
		} else if (e.key === 'Enter') { e.preventDefault(); void goto(openLink(t)); }
	}
	function rowClick(e: MouseEvent, t: TitleView) {
		const target = e.target as HTMLElement;
		if (selecting) {
			// While selecting, the whole row selects: its title link too.
			if (target.closest('button, input, label, [role="menu"]')) return;
			e.preventDefault();
			togglePick(t.id);
			return;
		}
		if (target.closest('a, button, input, label, [role="menu"]')) return;
		void goto(openLink(t));
	}

	// A to Z, only while sorted by name. Letters follow the sort, which skips a leading The, A or An.
	const jumps = $derived(pages?.page?.letters ? new Map(Object.entries(pages.page.letters)) : firstOfLetter(shown.map((t) => ({ id: t.id, name: sortName(t.name) }))));
	const railOn = $derived(sort.key === 'name' && !grouped && (pages?.page?.matched_titles ?? shown.length) > 12);
	let railFocus = $state('A');
	/** Where a title's line starts on the page (Posters: the row it sits in), or null when it is not shown (Rows and Banners start under the list's heading line): the letter rail goes there, and so does a place saved at another width. */
	export function topOf(id: number) { const si = idx.shownById.get(id); const at = view === 'posters' ? (si === undefined ? -1 : Math.floor(si / cols)) : (idx.entryById.get(id) ?? -1); const b = view === 'posters' ? null : listEl?.querySelector('.body'); return at < 0 ? null : listTop + beforePage + (b && listEl ? b.getBoundingClientRect().top - listEl.getBoundingClientRect().top : 0) + offsets[at]; }
	async function jump(letter: string) {
		let id = jumps.get(letter);
		if (id === undefined) return;
		if (pages && !idx.shownById.has(id)) { positioning = true; await loadMovieOffset?.(0, id); await tick(); }
		if (!pages && sort.dir === 'desc') id = [...shown].reverse().find((t) => letterOf(sortName(t.name)) === letter)?.id ?? id;
		railFocus = letter;
		const top = topOf(id);
		if (top !== null) window.scrollTo({ top: top - 120, behavior: reducedMotion() || virtual ? 'instant' : 'smooth' });
		scrollY = window.scrollY;
		active = idx.rowById.get(id) ?? -1;
		positioning = false;
	}
	$effect(() => {
		if (!jumps.has(railFocus)) railFocus = letters.find((l) => jumps.has(l)) ?? 'A';
	});

	function titleLink(t: TitleView): string {
		const url = page.shallow?.url ?? page.url;
		// Titles opened from the Library start on their Library tab unless the person chose Overview; the tab is always in the link, so the other-pages choice never applies here.
		const landing = t.kind === 'artist' ? '' : views.get('library.title.open') === 'overview' ? '&tab=overview' : '&tab=library#h-library';
		return to(`/library/${t.id}?returnTo=${encodeURIComponent(url.pathname + url.search)}${landing}`);
	}
	// Where a title opens: artists go to their music page from every view, the rest to the title page.
	function openLink(t: TitleView): string {
		return t.kind === 'artist' && t.ids?.musicbrainz ? artistHref(t.ids.musicbrainz) : titleLink(t);
	}
	// a show's bell opens its Library settings, where its seasons and episodes are ticked.
	const keepHref = (t: TitleView) => (t.kind === 'show' ? openLink(t).replace('&tab=overview', '&tab=library') : undefined);

	let foldOpen = $state<number | null>(null);
	let missingOf = $state<Record<number, EpisodeView[] | 'loading' | 'error'>>({});
	async function toggleMissing(t: TitleView) {
		foldOpen = foldOpen === t.id ? null : t.id;
		if (foldOpen !== t.id || Array.isArray(missingOf[t.id])) return;
		missingOf[t.id] = 'loading';
		try {
			const r = await api.get<{ episodes: EpisodeView[] }>(`/titles/${t.id}/episodes`);
			missingOf[t.id] = r.episodes;
		} catch {
			missingOf[t.id] = 'error';
		}
	}

	onMount(() => {
		void refreshWatched();
		const onResize = () => {
			viewH = window.innerHeight;
			vw = window.innerWidth;
			readTop();
		};
		onResize();
		window.addEventListener('resize', onResize);
		return () => (window.removeEventListener('resize', onResize), keeper.stop());
	});
</script>

<svelte:window bind:scrollY onscroll={keeper.mark} />
<!-- The rail column is kept while loading too, so the cards do not narrow when it appears. -->
<div class:has-rail={railOn || (!loaded && sort.key === 'name' && !grouped)} class="with-rail">
	<div class="content" use:boxWidth={(w) => (listWidth = w)}>
		<PageLoader loading={!loaded} label={tr('mediafiles.list.loading')} onretry={retryLoad}>
		{#if error}
			<LoadError hasData={false} message={plainReason(error).text} onretry={retryLoad} />
		{:else if (pages?.page?.kind_total ?? titles.length) === 0 || (!pages && shown.length === 0 && !q && !filtersOn)}
			{@const [firstAdd, ...moreAdds] = emptyAdds(kind, partOff)}
			<EmptyState icon="library" title={tr(kind === 'movie' ? 'mediafiles.list.noMovies' : kind === 'show' ? 'mediafiles.list.noShows' : kind === 'artist' ? 'mediafiles.list.noMusic' : 'mediafiles.list.nothingYet')} text={session.can('settings') ? tr('mediafiles.list.emptyHint') : undefined} action={firstAdd ? { label: addWords[firstAdd.kind], href: to(firstAdd.href), icon: 'search' } : undefined}>
				{#each moreAdds as a (a.kind)}<Button href={to(a.href)}>{addWords[a.kind]}</Button>{/each}
				{#if session.can('settings')}<Button href={to('/settings/library-folders')}>{tr('mediafiles.list.folders')}</Button>{/if}
			</EmptyState>
		{:else if (pages?.page?.entry_total ?? shown.length) === 0}
			<EmptyState compact icon="search" title={q && !filtersOn ? tr('mediafiles.list.nothingFor', { q }) : tr('mediafiles.list.nothingMatches')} action={filtersOn || q ? { label: tr('mediafiles.saved.clear'), onclick: clearFilters } : undefined} />
		{:else if view === 'posters'}
			<div class="body" style:height={virtual ? `${beforePage + offsets[offsets.length - 1] + afterPage - gapY}px` : undefined}>
			<ul class="grid" role="list" tabindex="-1" class:selecting style="--pcols: {cols}; gap: {gapY}px {gapX}px" style:padding-top={virtual ? `${beforePage+offsets[range.start]}px` : undefined} aria-label={tr('mediafiles.list.titlesOf', { kind: kindTitle })} bind:this={gridEl}>
				{#each cards as t, i (t.id)}
					{@const p = progressOf(t)}
					{@const ls = who === 'staff' ? libraryState(t) : null}
					<li class="item" style:--poster-ratio={posterRatio(t.kind)} aria-setsize={pages?.page?.matched_titles ?? shown.length} aria-posinset={(pages?.start ?? 0) + range.start * cols + i + 1} data-testid="library-card" data-title-id={t.id} data-letter={letterOf(sortName(t.name))} class:selected={picked.has(t.id)} class:last-opened={lastOpenedId === t.id}>
						<LibraryPoster title={t.name} year={posterYear(t, posterDates)} note={posterNote(t, posterDates)} href={openLink(t)} image={posterSrc(t.artwork[0], gridMin)} kind={t.kind === 'artist' ? 'artist' : t.kind === 'show' ? 'show' : 'movie'} vtName={artName(t.id)} status={ls} attention={needsAttention(ls)} bar={barOf(ls, p.have, p.total)} detail={posterDetail} extra={posterExtra(t)} facts={posterFacts(t)} score={sort.key === 'score' ? scoreText(t) : ''} kept={t.keep_up_to_date} keep={keepLook(t)} keepLabel={keepWords(t)} {canManage} {selecting} selected={picked.has(t.id)} onsearch={() => searchTitles([t.id])} onkeep={(k) => (t.kind === 'show' ? goto(keepHref(t) ?? openLink(t)) : setKeep([t.id], k))} seen={seenIds.has(t.id)} onseen={() => seenIds.add(t.id)} watched={titleWatched(t, watchedNow.ix)} />
						{#if selecting}
							<button type="button" class="pick" aria-pressed={picked.has(t.id)} aria-label={tr('mediafiles.list.select', { name: t.name })} onclick={() => togglePick(t.id)} data-testid="library-pick"><span class="pick-dot" aria-hidden="true">{#if picked.has(t.id)}<Icon name="check" size={14} stroke={3} />{/if}</span></button>
						{/if}
						{#if lastOpenedId === t.id}<span class="sr-only" data-testid="last-opened">{tr('mediafiles.list.lastOpened')}</span>{/if}
					</li>
				{/each}
			</ul>
			</div>
		{:else}
			<div class="rows {view}" class:v-rows={view === 'rows'} class:has-select={selecting} style="--row-title: {rowTitle}px; --acts-w: {actsW}px; --cols: {gridCols}; --table-min: {tableMin}px; --banner-w: {bannerW}px; --row-pad: {20 + touchActs + (view === 'table' && !phone && hiddenCols > 0 ? 16 : 0)}px" bind:this={listEl}>
				{#if view === 'rows' && !phone}
					<div class="lh" role="presentation" style="--facts: {factsTpl}">
						{#if selecting}<span></span>{/if}
						<span></span>
						<button type="button" class="h sort" aria-label={sort.key === 'name' ? tr('mediafiles.list.sorted', { what: tr('mediafiles.list.title'), dir: tr(sort.dir === 'asc' ? 'mediafiles.list.lowHigh' : 'mediafiles.list.highLow') }) : tr('mediafiles.list.title')} aria-pressed={sort.key === 'name'} onclick={() => setSort('name')}>{tr('mediafiles.list.title')}{#if sort.key === 'name'}<span class="dir">{sort.dir === 'asc' ? '↑' : '↓'}</span>{/if}</button>
						<span></span>{#if !rowCols.length}<span></span>{/if}
						{#each rowCols as c (c.id)}
							{@const sk = columnSort[c.id]}
							{#if sk && sortsFor(kind === 'all' ? 'all' : libKind).includes(sk)}
								<button type="button" class="h sort" aria-label={sort.key === sk ? tr('mediafiles.list.sorted', { what: c.label, dir: tr(sort.dir === 'asc' ? 'mediafiles.list.lowHigh' : 'mediafiles.list.highLow') }) : c.label} aria-pressed={sort.key === sk} onclick={() => setSort(sk)}>{c.label}{#if sort.key === sk}<span class="dir">{sort.dir === 'asc' ? '↑' : '↓'}</span>{/if}</button>
							{:else}
								<span class="h">{c.label}</span>
							{/if}
						{/each}
						{#if rowCut}<span class="h more" title={tr(rowCut === 1 ? 'mediafiles.list.moreColOne' : 'mediafiles.list.moreColMany', { n: rowCut })}>+{rowCut}</span>{/if}
						<span></span>
					</div>
				{/if}
				{#if view === 'table' && !phone}
					<div class="row head" role="presentation">
						<span class="h banner-h">{tr('mediafiles.list.banner')}</span>
						<span></span>
						<button type="button" class="h sort" aria-label={sort.key === 'name' ? tr('mediafiles.list.sorted', { what: tr('mediafiles.list.title'), dir: tr(sort.dir === 'asc' ? 'mediafiles.list.lowHigh' : 'mediafiles.list.highLow') }) : tr('mediafiles.list.title')} aria-pressed={sort.key === 'name'} onclick={() => setSort('name')}>{tr('mediafiles.list.title')}{#if sort.key === 'name'}<span class="dir">{sort.dir === 'asc' ? '↑' : '↓'}</span>{/if}</button>
						{#if kind !== 'all'}
							{#each shownCols as c (c.id)}
								{@const sk = columnSort[c.id]}
								{#if sk && sortsFor(libKind).includes(sk)}
									<button type="button" class="h sort" class:num={c.numeric} aria-label={sort.key === sk ? tr('mediafiles.list.sorted', { what: c.label, dir: tr(sort.dir === 'asc' ? 'mediafiles.list.lowHigh' : 'mediafiles.list.highLow') }) : c.label} aria-pressed={sort.key === sk} onclick={() => setSort(sk)}>{c.label}{#if sort.key === sk}<span class="dir">{sort.dir === 'asc' ? '↑' : '↓'}</span>{/if}</button>
								{:else}
									<span class="h" class:num={c.numeric}>{c.label}</span>
								{/if}
							{/each}
						{/if}
						{#if hiddenCols > 0}<span class="h more" title={tr(hiddenCols === 1 ? 'mediafiles.list.moreColOne' : 'mediafiles.list.moreColMany', { n: hiddenCols })}>+{hiddenCols}</span>{/if}
					</div>
				{/if}
				<div class="body" style:height={virtual ? `${beforePage+offsets[entries.length]+afterPage}px` : undefined}>
					<div style:padding-top={virtual ? `${beforePage+offsets[range.start]}px` : undefined} role="list" aria-label={tr('mediafiles.list.titlesOf', { kind: kindTitle })}>
						{#each slice as e (e.key)}
							{#if e.type === 'head'}
								<div use:measure={e.key} data-key={e.key}>
								<div class="series-head">
									<h2>{e.name}</h2>
									<span>{tr('mediafiles.list.inLibraryCount', { n: e.count })}</span>
									{#if e.id}<a href={to(`/library/collections/${e.id}`)}>{tr('mediafiles.list.openCollection')}</a>{/if}
								</div>
								{#if e.id && missing !== 'off'}<CollectionMissing name={e.name} info={missingOfSet(e.id)} {flow} keep={canManage ? keepOf(e.id) : undefined} onkeep={setKeepSet ? (on) => setKeepSet(e.id, on) : undefined} />{/if}
								</div>
							{:else}
								{@const t = e.t}
								{@const st = exceptionChip(filter.status, posterStatus(t, who))}
								{@const ls = libraryState(t)}
								{@const p = progressOf(t)}
								{@const requester = requestedBy(t)}
								{@const gaps = filter.status === 'gaps'}
								{@const foldN = (gaps ? t.show?.gaps : t.show?.missing) ?? 0}
								{@const fold = (gaps || filter.status === 'missing') && t.kind === 'show' && foldN > 0}
								{@const ri = idx.rowById.get(t.id) ?? -1}
								{@const wm = titleWatched(t, watchedNow.ix)}
								<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
								<div
									class="entry"
									role="listitem"
									tabindex={ri === active ? 0 : -1}
									aria-label="{t.name}{t.year ? `, ${t.year}` : ''}{wm ? `, ${watchedWords(wm, tr)}` : ''}{picked.has(t.id) ? `, ${tr('mediafiles.list.selectedWord')}` : ''}"
									data-key={e.key}
									data-testid="library-row"
									data-title-id={t.id}
									data-letter={letterOf(sortName(t.name))}
									class:selected={picked.has(t.id)}
									class:last-opened={lastOpenedId === t.id}
									class:first={e.key === entries[0]?.key}
									use:measure={e.key}
									onkeydown={(ev) => rowKey(ev, t)}
									onfocus={() => (active = ri)}
									onclick={(ev) => rowClick(ev, t)}
								>
									{#if view === 'rows'}
										<div class="lr" class:ph={phone} style="--facts: {factsTpl}; --row-h: {phone ? 60 : 54}px">
											{#if selecting}<span class="lsel"><input type="checkbox" class="pick-box lpick" checked={picked.has(t.id)} aria-label={tr('mediafiles.list.select', { name: t.name })} tabindex="-1" onchange={() => togglePick(t.id)} data-testid="library-pick" /></span>{/if}
											<span class="lp" style:--poster-ratio={posterRatio(t.kind)} class:round={t.kind === 'artist'}>
												<Poster src={t.artwork[0]} name={t.name} />{#if phone}<WatchedMark mark={wm} look="bar" />{/if}
											</span>
											<span class="lt">
												<a href={openLink(t)} tabindex="-1" dir="auto">{t.name}</a>
												{#if !phone && t.year}<small>{t.year}</small>{/if}
												{#if phone}{@const fc = factCols[0]}<span class="lsub"><PersonText text={[rowStatus ? ls?.label : '', fc ? rowCell(t, fc, p, seriesOf(t)) : ''].filter(Boolean).join(' · ')} /></span>{/if}
											</span>
											{#if !phone}
												<span class="lk"><KeepBell look={keepLook(t)} label={keepWords(t)} href={keepHref(t)} /></span>{#if !rowCols.length}<span></span>{/if}
												{#each rowCols as c (c.id)}
													{#if c.id === 'status'}<span class="ls {ls?.tone ?? 'idle'}" class:half={ls?.half} title={ls?.detail ?? ls?.label} data-testid="library-status" data-state={ls?.key}><i class="dot" aria-hidden="true"></i><span class="ls-l">{ls?.label ?? '—'}</span></span>
													{:else}<span class="lc" title={cellTitle(t, c, seriesOf(t))}><PersonText text={rowCell(t, c, p, seriesOf(t)) || '—'} /></span>{/if}
												{/each}
												{#if rowCut}<span></span>{/if}
												<span class="acts">
													{#if canManage && !selecting}
														<IconButton icon="search" size="sm" tipSide="below-end" label={tr('mediafiles.poster.searchFor', { title: t.name })} tabindex={ri === active ? 0 : -1} onclick={() => searchTitles([t.id])} />
														<IconButton icon="refresh" size="sm" tipSide="below-end" label={tr('mediafiles.list.refresh', { name: t.name })} tabindex={ri === active ? 0 : -1} onclick={() => refreshTitle(t)} />
														<IconButton icon="tools" size="sm" tipSide="below-end" label={tr('mediafiles.list.edit', { name: t.name })} tabindex={ri === active ? 0 : -1} href={titleLink(t)} />
													{/if}
												</span>
											{:else}
												<small class="lyr">{t.year ?? ''}</small>
											{/if}
											<span class="sr-only">{progressText(t)}</span>
										</div>
									{:else if view === 'table'}
										<div class="row" style:--row-h="{rowH(t.kind)}px">
											<span class="art"><BannerArt title={t} width={phone ? listWidth : bannerW} /></span>
											<span class="state">
												{#if selecting}<input type="checkbox" class="pick-box" checked={picked.has(t.id)} aria-label={tr('mediafiles.list.select', { name: t.name })} tabindex="-1" onchange={() => togglePick(t.id)} data-testid="library-pick" />
												{:else}<KeepBell look={keepLook(t)} label={keepWords(t)} href={keepHref(t)} />{/if}
											</span>
											<span class="name">
												<a href={openLink(t)} tabindex="-1" dir="auto">{t.name}</a>
												<span class="sub">
													{#if kind === 'all'}{kindLabel(t.kind)}{#if t.year}{' · '}{t.year}{/if}{#if sort.key === 'score' && !phone && scoreText(t)}{' · '}★ {scoreText(t)}{/if}{/if}
													{#if ls && (kind === 'all' || phone || (chosenCols.some((c) => c.id === 'status') && !shownCols.some((c) => c.id === 'status')))}<span class="ls {ls.tone}" class:half={ls.half} title={ls.detail ?? ls.label} data-testid="library-status" data-state={ls.key}><i class="dot" aria-hidden="true"></i>{ls.label}</span>{/if}
												</span>
												{#if phone}<span class="facts"><PersonText text={factCols.slice(0, 3).map((c) => (isProgressCol(c) ? ((p.all ?? p.total) ? `${p.have}/${p.all ?? p.total}` : '') : cell(t, c, seriesOf(t)))).filter(Boolean).join(' · ')} /></span>{/if}
											</span>
											{#if kind !== 'all'}
												{#each shownCols as c (c.id)}
													{#if c.id === 'status'}
														<span class="c lstate {ls?.tone ?? 'idle'}" title={ls?.detail ?? ls?.label} data-testid="library-status" data-state={ls?.key}>
															{#if ls}
																<span class="ls-line ls {ls.tone}" class:half={ls.half}><i class="dot" aria-hidden="true"></i><span class="ls-t">{ls.label}</span></span>
																{#if ls.percent !== undefined}<span class="meter ls-bar" aria-hidden="true"><i style="width: {ls.percent}%"></i></span>{/if}
															{:else}—{/if}
														</span>
													{:else if isProgressCol(c)}
														<span class="c prog">
															<span class="meter {tone(t)}"><i style="width: {p.total ? (p.have / p.total) * 100 : 0}%"></i></span>
															<span class="num-t">{p.have}/{p.all ?? p.total}</span>
															<span class="sr-only">{progressText(t)}</span>
														</span>
													{:else}
														<span class="c" class:num={c.numeric} class:path={c.id === 'path'} title={cellTitle(t, c, seriesOf(t))}><PersonText text={cell(t, c, seriesOf(t)) || '—'} /></span>
													{/if}
												{/each}
											{/if}
											<span class="acts">
												{#if canManage && !selecting}
													<IconButton icon="search" size="sm" tipSide="below-end" label={tr('mediafiles.poster.searchFor', { title: t.name })} tabindex={ri === active ? 0 : -1} onclick={() => searchTitles([t.id])} />
													<IconButton icon="refresh" size="sm" tipSide="below-end" label={tr('mediafiles.list.refresh', { name: t.name })} tabindex={ri === active ? 0 : -1} onclick={() => refreshTitle(t)} />
													<IconButton icon="tools" size="sm" tipSide="below-end" label={tr('mediafiles.list.edit', { name: t.name })} tabindex={ri === active ? 0 : -1} href={titleLink(t)} />
												{/if}
											</span>
											{#if kind === 'all' || phone}<span class="sr-only">{progressText(t)}</span>{/if}
										</div>
									{:else}
										<div class="ov" class:music={t.kind === 'artist'}>
											<a class="ov-poster" style:--poster-ratio={posterRatio(t.kind)} href={openLink(t)} tabindex="-1" aria-hidden="true"><Poster src={t.artwork[0]} name={t.name} /><WatchedMark mark={wm} /></a>
											<div class="ov-main">
												<h2><a href={openLink(t)} tabindex="-1" title={t.name} dir="auto">{t.name}</a>{#if t.year}<span class="yr">{t.year}</span>{/if}<span class="ov-keep"><KeepBell look={keepLook(t)} label={keepWords(t)} size={15} href={keepHref(t)} /></span></h2>
												{#if t.kind === 'artist'}
													{#if t.artist?.bio}<p class="ov-text ov-bio">{t.artist.bio}</p>{/if}
												{:else}
													<p class="ov-text" dir="auto">{t.overview || tr('mediafiles.list.noDescription')}</p>
												{/if}
												{#if t.kind !== 'movie'}
													<span class="ov-prog">
														<span class="meter {tone(t)}" aria-hidden="true"><i style="width: {p.total ? (p.have / p.total) * 100 : 0}%"></i></span>
														{#if p.all ?? p.total}<span class="ov-count" aria-hidden="true">{p.have}/{p.all ?? p.total}</span>{/if}
													</span>
												{/if}
												<span class="sr-only">{progressText(t)}</span>
											</div>
											<!-- The status leads on its own line (never cut short); under it only facts that say something. -->
											<dl class="ov-facts">
												{#if ls && rowStatus}<dt class="sr-only">{tr('mediafiles.col.status')}</dt><dd class="ov-state"><span class="ls {ls.tone}" class:half={ls.half}><i class="dot" aria-hidden="true"></i>{ls.label}</span></dd>{/if}
												{#each chosenCols.filter((c) => !isProgressCol(c) && c.id !== 'status') as c (c.id)}{#if cell(t, c, seriesOf(t))}<dt>{c.label}</dt><dd title={personText(cell(t, c, seriesOf(t)))}><PersonText text={cell(t, c, seriesOf(t))} /></dd>{/if}{/each}
											</dl>
											{#if selecting}<input type="checkbox" class="pick-box ov-pick" checked={picked.has(t.id)} aria-label={tr('mediafiles.list.select', { name: t.name })} tabindex="-1" onchange={() => togglePick(t.id)} data-testid="library-pick" />{/if}
										</div>
									{/if}
									{#if fold}
										{@const all = missingOf[t.id]}
										{@const eps = Array.isArray(all) ? missingEpisodes(all, gaps) : all}
										<div class="fold">
											<Button variant="plain" size="sm" icon="chevronRight" class="fold-btn" aria-expanded={foldOpen === t.id} aria-controls="missing-{t.id}" onclick={() => toggleMissing(t)} data-testid="missing-fold">{tr(foldN === 1 ? 'mediafiles.list.missingEpOne' : 'mediafiles.list.missingEpMany', { n: foldN })}</Button>
											{#if foldOpen === t.id}
												<div id="missing-{t.id}" class="fold-body" data-testid="missing-episodes" in:grow out:shrink>
													{#if eps === 'loading' || eps === undefined}<Skeleton lines={2} />
													{:else if eps === 'error'}<p class="fold-note">{tr('mediafiles.list.episodesFailed')} <a href={titleLink(t)}>{tr('mediafiles.list.openName', { name: t.name })}</a></p>
													{:else if eps.length === 0}<p class="fold-note">{tr('mediafiles.list.nothingMissing')}</p>
													{:else}
														<ul>
															{#each eps as ep (ep.id)}
																<li data-testid="missing-episode"><span class="ep-code">{episodeLabel(ep, t.show?.episode_order ?? '')}</span> <span class="ep-name">{ep.name || tr('shows.page.nameUnknown')}</span>{#if ep.air_date}<span class="ep-date"> · {date(ep.air_date)}</span>{/if}{#if ep.slots[0] && ep.slots[0].state !== 'wanted'}{' '}{@const es = audienceStatus(slotKind(ep.slots[0].state), who, { tracked: true })}<StatusPill kind={es.kind} label={who === 'staff' ? serverWords(ep.slots[0].state_label) : es.label} />{/if}</li>
															{/each}
														</ul>
													{/if}
												</div>
											{/if}
										</div>
									{/if}
									{#if lastOpenedId === t.id}<span class="sr-only" data-testid="last-opened">{tr('mediafiles.list.lastOpened')}</span>{/if}
									{#if requester && view !== 'rows'}
										<p class="row-notes">
											<span class="requester" data-testid="requested-by"><PersonText text={tr('mediafiles.view.askedBy', { name: requester })} /></span>
										</p>
									{/if}
								</div>
							{/if}
						{/each}
					</div>
				</div>
			</div>
		{/if}
		</PageLoader>
	</div>
	{#if railOn && loaded && !error}<LibraryLetterRail {jumps} bind:focus={railFocus} onjump={jump} />{/if}
</div>

<style>
	.content { min-width: 0; }
	.with-rail { min-width: 0; }
	.with-rail.has-rail { display: grid; grid-template-columns: minmax(0, 1fr) 26px; gap: 12px; align-items: start; }
	/* Rows: a ledger. 54 px a title, a small poster, the name and year, the kept bell, the status with its colour dot, three facts, the actions. */
	.lh, .lr { display: grid; grid-template-columns: 52px minmax(var(--row-title, 190px), 1fr) 26px var(--facts, 150px) var(--acts-w, 12px); align-items: center; gap: 0 12px; }
	.rows.has-select .lh, .rows.has-select .lr { grid-template-columns: 28px 52px minmax(var(--row-title, 190px), 1fr) 26px var(--facts, 150px) var(--acts-w, 12px); }
	.lk { display: flex; }
	.lsel { display: grid; place-items: center; padding-inline-start: 10px; }
	.lr { position: relative; }
	.lh { position: relative; min-height: 40px; padding-inline-end: 10px; background: color-mix(in srgb, var(--text) 3%, transparent); border-bottom: 1px solid var(--line); }
	.lr { height: var(--row-h, 54px); padding-inline-end: 10px; }
	.rows.v-rows .entry::before { left: 0; right: 0; }
	.lp { position: relative; display: block; width: 32px; margin-inline-start: 10px; border-radius: calc(5px * var(--radius-scale, 1)); overflow: hidden; box-shadow: 0 0 0 1px var(--line); }
	.lp.round { border-radius: 50%; }
	.lpick { display: block; margin: 0 auto; }
	/* A long title wraps and its year drops under it, instead of floating in a column of its own. */
	.lt { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 8px; min-width: 0; }
	.lt a { min-width: 0; color: var(--text); font: 600 14px/1.25 var(--font-ui); text-decoration: none; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
	.lt small { flex: none; color: var(--text-muted); font: 500 12.5px/1 var(--font-ui); }
	.ls { display: inline-flex; align-items: center; gap: 7px; min-width: 0; color: var(--text); font: var(--t-callout); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	/* A table cell's status wraps to a second line instead of cutting off a longer translation. */
	.ls-l { min-width: 0; white-space: normal; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
	.ls .dot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--text-faint); }
	.ls.ok .dot { background: var(--ok); } /* half full while some of what is out is not there */ .ls.half .dot { background: linear-gradient(90deg, var(--ok) 50%, transparent 50%); box-shadow: inset 0 0 0 1.5px var(--ok); }
	.ls.info .dot { background: var(--info); }
	.ls.wait .dot { background: var(--wait); }
	.ls.fail .dot { background: var(--fail); }
	.ls.fail { color: var(--fail-text); }
	.ls.idle { color: var(--text-muted); }
	.lc { min-width: 0; color: var(--text-muted); font: var(--t-callout); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lr .acts { top: 50%; }
	/* Phone rows (chosen by the list's own width): the poster, the name over "status · fact", the year at the right. */
	.lr.ph { grid-template-columns: 50px minmax(0, 1fr) auto; height: 60px; padding-inline-end: 12px; }
	.rows.has-select .lr.ph { grid-template-columns: 28px 50px minmax(0, 1fr) auto; }
	.lr.ph .lp { width: 36px; margin-inline-start: 8px; }
	.lr.ph .lt { flex-direction: column; align-items: flex-start; gap: 3px; }
	.lr.ph .lt a { max-width: 100%; }
	.lsub { color: var(--text-muted); font: var(--t-footnote); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%; }
	.lyr { color: var(--text-muted); font: 500 12px/1 var(--font-ui); }

	.rows { position: relative; isolation: isolate; min-width: 0; border-radius: var(--r-modal); background: linear-gradient(180deg, var(--sheet-a), var(--sheet-b) 420px); box-shadow: var(--edge), var(--drop); overflow: clip; }
	/* A whisper of grain keeps the flat colour from looking printed (as on Home's tiles). */
	.rows::before { content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none; opacity: .05; background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='180' height='180'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='2' stitchTiles='stitch'/%3E%3CfeColorMatrix values='0 0 0 0 .5 0 0 0 0 .5 0 0 0 0 .5 0 0 0 1 0'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E"); }
	.row { display: grid; grid-template-columns: var(--cols); align-items: center; gap: 0 16px; min-height: var(--row-h, 100px); padding: 0 var(--row-pad, 20px) 0 8px; width: 100%; box-sizing: border-box; }
	/* The virtual list moves its own rows (a top spacer); the browser's scroll anchoring must not also correct for them, or the two chase each other. */
	.body { overflow-anchor: none; }
	.row.head { position: relative; min-height: 40px; background: color-mix(in srgb, var(--text) 3%, transparent); border-bottom: 1px solid var(--line); }
	/* Sentence case, like Downloads' column headings. A long translated heading wraps inside its column and hyphenates a too-long word. */
	.h { color: color-mix(in srgb, var(--text) 78%, transparent); font: 600 12px/1.1 var(--font-ui); text-align: left; white-space: normal; overflow-wrap: break-word; hyphens: auto; }
	.h.more { position: absolute; right: 6px; top: 50%; translate: 0 -50%; padding: 3px 5px; border-radius: var(--r-sm); background: color-mix(in srgb, var(--text) 8%, transparent); letter-spacing: 0; cursor: help; }
	/* In Rows the mark has its own 28 px track at the end of the facts. */
	.lh .h.more { position: static; translate: none; justify-self: start; }
	/* Numbers read from the left, as in Rows, so the last column sits beside the one before it, not against the far edge. */
	.sort { display: inline-flex; align-items: center; gap: 4px; padding: 6px 0; border: 0; background: none; cursor: pointer; }
	.sort[aria-pressed='true'] { color: var(--text); }
	.sort:hover { color: var(--text); }
	.sort:focus-visible { outline: none; box-shadow: var(--focus-ring); border-radius: var(--r-sm); }
	.dir { color: var(--accent); }
	.entry { position: relative; outline: none; cursor: pointer; scroll-margin-top: 84px; transition: background var(--dur-fast) var(--ease-out); }
	:global(.library.selecting) .entry, :global(.library.selecting) .grid > li { scroll-margin-bottom: 120px; }
	/* Every row carries its top line, so a row's height never changes when the virtual window drops the row above it (that would nudge the list 1px). */
	/* The line between rows is drawn, not a border, and starts after the picture. */
	.entry::before { content: ''; position: absolute; top: 0; left: 20px; right: 20px; height: 1px; background: var(--line); pointer-events: none; }
	.rows.table .entry::before { left: calc(var(--banner-w, 0px) + 24px); }
	.rows.overview .entry::before { left: 16px; }
	.entry.first::before { display: none; }
	.entry:hover { background: color-mix(in srgb, var(--text) 4%, transparent); }
	.entry:focus-visible { box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.entry.selected { background: color-mix(in srgb, var(--accent) 9%, transparent); }
	/* Coming back from a title, the one you opened is marked by a thin line that fades away by itself. */
	.entry.last-opened { animation: last-row 2.6s var(--ease-out) both; }
	@media (prefers-reduced-motion: reduce) {
		.entry.last-opened { animation: none; box-shadow: inset 2px 0 0 color-mix(in srgb, var(--text-muted) 70%, transparent); }
		.grid > li.last-opened { animation: none; outline-color: color-mix(in srgb, var(--text-muted) 60%, transparent); }
		.meter i { transition: none; }
	}
	@keyframes last-row { 0%, 65% { box-shadow: inset 2px 0 0 color-mix(in srgb, var(--text-muted) 70%, transparent); } 100% { box-shadow: inset 2px 0 0 transparent; } }
	@keyframes last-ring { 0%, 65% { outline-color: color-mix(in srgb, var(--text-muted) 60%, transparent); } 100% { outline-color: transparent; } }
	.state { display: grid; place-items: center; }
	/* The banner is a picture set into the sheet: rounded, lit on its top edge, a short shadow under it. */
	.art { position: relative; display: block; min-width: 0; align-self: center; --banner-r: calc(12px * var(--radius-scale, 1)); border-radius: var(--r-card); box-shadow: 0 1px 2px light-dark(rgb(20 24 40 / 12%), color-mix(in srgb, var(--shade, #000) 50%, transparent)), 0 10px 18px -12px light-dark(rgb(20 24 40 / 50%), color-mix(in srgb, var(--shade, #000) 90%, transparent)); transition: box-shadow var(--dur) var(--ease-out), transform var(--dur) var(--ease-out); }
	.art::after { content: ''; position: absolute; inset: 0; z-index: 3; border-radius: inherit; box-shadow: inset 0 1px 0 rgb(255 255 255 / 16%), inset 0 0 0 1px rgb(255 255 255 / 7%); pointer-events: none; }
	.art :global(img:not(.logo)) { transition: opacity var(--dur) var(--ease-out), filter var(--dur-fast) var(--ease-out), scale var(--dur-slow) var(--ease-out); }
	.entry:hover .art :global(img:not(.logo)) { filter: brightness(1.12) saturate(1.05); }
	@media (prefers-reduced-motion: no-preference) { .entry:hover .art :global(img:not(.logo)) { scale: 1.02; } }
	.name { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
	.name a { color: var(--text); font: var(--t-title3, var(--t-headline)); font-weight: 600; text-decoration: none; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow-wrap: anywhere; }
	.sub { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; color: var(--text-muted); font: var(--t-footnote); }
	.sub:empty { display: none; }
	.facts { color: var(--text-muted); font: var(--t-footnote); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.c { min-width: 0; color: var(--text); font: var(--t-callout); font-variant-numeric: tabular-nums; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.c.path { color: var(--text-muted); font: var(--t-footnote); font-family: var(--font-mono, ui-monospace, monospace); direction: rtl; text-align: left; }
	.prog { display: grid; grid-template-columns: 1fr auto; align-items: center; gap: 8px; }
	.lstate { display: flex; flex-direction: column; gap: 5px; }
	.ls-line { display: inline-flex; align-items: center; gap: 6px; min-width: 0; }
	.ls-t { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.lstate.ok .ls-line :global(svg) { color: var(--ok); }
	.lstate.info .ls-line :global(svg) { color: var(--info); }
	.lstate.wait .ls-line :global(svg) { color: var(--wait); }
	.lstate.fail { color: var(--fail-text); }
	.lstate.idle { color: var(--text-muted); }
	.ls-bar { max-width: 140px; }
	.lstate.info .ls-bar i { background: var(--info); }
	.lstate.fail .ls-bar i { background: var(--fail); }
	.lstate.idle .ls-bar i { background: var(--text-faint); }
	.num-t { color: var(--text-muted); font: var(--t-footnote); font-variant-numeric: tabular-nums; }
	.acts { position: absolute; right: 10px; top: calc(var(--row-h, 100px) / 2); translate: 0 -50%; z-index: 1; display: flex; gap: 2px; padding: 4px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--sheet-a) 86%, transparent); box-shadow: var(--shadow-card), inset 0 1px 0 rgb(255 255 255 / 6%); backdrop-filter: blur(8px); opacity: 0; transition: opacity var(--dur-fast) var(--ease-out); }
	.acts:empty { display: none; }
	.entry:hover .acts, .entry:focus-within .acts { opacity: 1; }
	@media (hover: none) { .acts { opacity: 1; } }

	.meter { position: relative; display: block; height: 5px; border-radius: calc(99px * var(--radius-scale, 1)); background: var(--surface-3); overflow: hidden; }
	.meter i { position: absolute; inset: 0 auto 0 0; border-radius: inherit; background: var(--text-muted); transition: width var(--dur-slow) var(--ease-out); }
	.meter.full i { background: var(--ok, #2fa36b); }
	.meter.gap i { background: var(--warn, #d9822b); }
	.meter.gap { background: color-mix(in srgb, var(--fail, #d64545) 28%, var(--surface-3)); }
	.meter.later i { background: var(--info, #3b82f6); }
	.meter.none i { background: var(--text-muted); }

	.series-head { display: flex; align-items: baseline; gap: 12px; padding: 18px 16px 10px; background: var(--surface-2); border-top: 1px solid var(--line); }
	.series-head h2 { margin: 0; font: var(--t-headline); }
	.series-head span { color: var(--text-muted); font: var(--t-footnote); }
	.series-head a { margin-left: auto; color: var(--accent-text); font: var(--t-footnote); font-weight: 600; }

	.ov { display: grid; grid-template-columns: 92px minmax(0, 1fr) minmax(200px, 264px); gap: 18px 24px; padding: 14px 20px 14px 16px; }
	.ov-poster { position: relative; display: block; border-radius: calc(8px * var(--radius-scale, 1)); overflow: hidden; }
	.ov-main { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
	.ov h2 { margin: 0; font: var(--t-title3); display: flex; align-items: baseline; gap: 10px; }
	/* A long name wraps (up to three lines) beside the year and the bell, which never break. */
	.ov h2 a { flex: 0 1 auto; min-width: 0; color: var(--text); text-decoration: none; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; overflow-wrap: break-word; }
	.yr { flex: none; white-space: nowrap; color: var(--text-muted); font: var(--t-callout); font-variant-numeric: tabular-nums; }
	.ov-text { margin: 0; color: var(--text-muted); font: var(--t-callout); display: -webkit-box; -webkit-line-clamp: 3; line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
	/* A description reads best at a book's line length; the rest of the row is the facts'. */
	.ov-text { max-width: 68ch; }
	.ov-prog { display: flex; align-items: center; gap: 10px; margin-top: auto; }
	.ov .meter { flex: 0 1 280px; }
	.ov-count { color: var(--text-muted); font: var(--t-footnote); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.ov-keep { flex: none; align-self: flex-start; }
	.ov-facts { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 6px 12px; margin: 0; align-content: start; font: var(--t-footnote); }
	.ov-facts dt { color: var(--text-muted); }
	.ov-facts dd { margin: 0; text-align: right; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ov-facts dd.ov-state { grid-column: 1 / -1; justify-self: end; max-width: 100%; margin-bottom: 4px; overflow: visible; }
	.ov-pick { position: absolute; right: 14px; top: 14px; }
	/* Music: a square photo that keeps its shape, and two or three lines of bio. */
	.ov.music .ov-poster { align-self: start; }

	.grid:focus { outline: none; }
	.grid { display: grid; grid-template-columns: repeat(var(--pcols, 1), minmax(0, 1fr)); margin: 0; padding: 0; list-style: none; }
	/* Posters: no paint containment here, so the lift, tilt and shadow are never clipped. */
	.grid > li { position: relative; min-width: 0; display: flex; flex-direction: column; gap: 4px; scroll-margin-top: 120px; }
	.grid > li:hover, .grid > li:focus-within { z-index: 2; }
	.grid > li.last-opened { outline: 1px solid transparent; outline-offset: 4px; border-radius: var(--r-card); animation: last-ring 2.6s var(--ease-out) both; }
	.grid > li.selected { outline: 2px solid color-mix(in srgb, var(--text) 35%, transparent); outline-offset: 4px; border-radius: var(--r-card); }
	.pick { position: absolute; inset: 0 0 auto 0; aspect-ratio: var(--poster-ratio, 2 / 3); z-index: 3; display: block; padding: 0; border: 0; border-radius: var(--r-card); background: transparent; cursor: pointer; }
	.pick[aria-pressed='true'] { background: rgb(0 0 0 / 30%); box-shadow: inset 0 0 0 3px color-mix(in srgb, var(--text) 35%, transparent); }
	.pick:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.pick-dot { position: absolute; left: 8px; top: 8px; width: 24px; height: 24px; display: grid; place-items: center; border-radius: 50%; border: 2px solid #fff; background: rgb(0 0 0 / 35%); color: #fff; }
	.pick[aria-pressed='true'] .pick-dot { background: var(--accent-fill); border-color: var(--accent-fill); color: var(--accent-ink, #fff); animation: pick-pop var(--dur) var(--ease-spring); }
	.grid .pick { animation: pick-in var(--dur-fast) var(--ease-out); }
	@keyframes pick-pop { from { transform: scale(0.6); } }
	@keyframes pick-in { from { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) { .pick[aria-pressed='true'] .pick-dot, .grid .pick { animation: none; } }
	.pick-box { width: 18px; height: 18px; accent-color: var(--accent); }
	.requester { color: var(--text-muted); font: var(--t-footnote); overflow-wrap: anywhere; }
	.row-notes { display: flex; flex-wrap: wrap; gap: 4px 12px; margin: -6px 0 0; padding: 0 12px 10px 54px; }
	.rows.table .row-notes, .rows.table .fold { padding-left: calc(var(--banner-w, 0px) + 68px); }
	.fold { padding: 0 12px 10px 54px; }
	.fold-body { margin-top: 6px; padding: 8px 12px; border-radius: var(--r-btn); background: var(--surface-2); }
	:global(.fold-btn svg:first-child) { transition: rotate var(--dur-fast) var(--ease-out); }
	:global(.fold-btn[aria-expanded="true"] svg:first-child) { rotate: 90deg; }
	.fold-body ul { display: flex; flex-direction: column; gap: 6px; margin: 0; padding: 0; list-style: none; font: var(--t-callout); }
	.fold-body li { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 6px; min-width: 0; }
	.ep-code { color: var(--text-muted); font-variant-numeric: tabular-nums; }
	.ep-name { overflow-wrap: anywhere; }
	.ep-date { color: var(--text-muted); }
	.fold-note { margin: 0; color: var(--text-muted); font: var(--t-callout); }
	@media (max-width: 639px) {
		.with-rail.has-rail { grid-template-columns: minmax(0, 1fr) 20px; gap: 6px; }
		.rows.table { overflow: clip; } .rows.table > .body { min-width: 0; }
		.row { grid-template-columns: 1fr auto; grid-template-areas: 'art art' 'name acts'; gap: 10px 8px; min-width: 0; padding: 0 12px 12px; }
		.row > .art { margin: 0 -12px; --banner-r: 0; border-radius: 0; box-shadow: none; }
		.row > .art::after { display: none; } .rows.table .entry::before { left: 0; right: 0; }
		.rows.table .row { min-height: 0; }
		.row > .state { position: absolute; right: 20px; top: 20px; z-index: 1; }
		.row > .state :global(.keep) { background: rgb(0 0 0 / 55%); color: #fff; }
		.row > .state :global(.keep.on), .row > .state :global(.keep.part) { background: color-mix(in srgb, var(--ok, #2fa36b) 85%, #000); color: #fff; }
		.row > .art { grid-area: art; } .row > .name { grid-area: name; }
		.row > .acts { grid-area: acts; position: static; translate: none; padding: 0; background: none; box-shadow: none; backdrop-filter: none; opacity: 1; }
		.row > .c { display: none; }
		.ov { grid-template-columns: 72px minmax(0, 1fr); }
		.ov-facts { grid-column: 1 / -1; } .ov-facts dd.ov-state { justify-self: start; }
		.ov-bio { -webkit-line-clamp: 2; line-clamp: 2; }
		.fold, .row-notes, .rows.table .fold, .rows.table .row-notes { padding-left: 12px; }
	}
</style>
