<!-- Search's Filters button and sheet (#1222): one year or a range, a rating range, and every genre as a chip (tap to include, again to leave out, again to clear). A side panel on wide screens, a bottom sheet on phones. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '../ui/Button.svelte';
	import Chip from '../ui/Chip.svelte';
	import Field from '../ui/Field.svelte';
	import Sheet from '../ui/Sheet.svelte';
	import SegmentedControl from '../ui/SegmentedControl.svelte';
	import { GENRES } from './genres.ts';
	import { filterCount, genreState, noFilters, stepGenre, type SearchFilters } from './search-filters.ts';

	let { value, kind, onchange }: { value: SearchFilters; kind?: string; onchange: (f: SearchFilters) => void } = $props();

	let open = $state(false);
	let draft = $state<SearchFilters>(noFilters());
	let mode = $state<'one' | 'range'>('one');
	let fromText = $state('');
	let toText = $state('');
	const count = $derived(filterCount(value));
	const thisYear = new Date().getFullYear();

	/** The genres for this tab: TMDB's list for movies or shows (under All, movies' plus the show-only ones), and Anime. */
	const genres = $derived.by(() => {
		const list = kind === 'show' ? GENRES.show : kind === 'movie' ? GENRES.movie : [...GENRES.movie, ...GENRES.show.filter((g) => g.id === 10762 || g.id === 10764)];
		const out = [...list.map((g) => ({ value: g.en ?? '', label: g.name })), { value: 'Anime', label: t('discover.searchFilters.anime') }];
		// A genre set on another tab stays visible so it can be cleared.
		for (const v of [...draft.genres, ...draft.without]) if (!out.some((g) => g.value === v)) out.push({ value: v, label: nameOf(v) });
		return out.sort((a, b) => a.label.localeCompare(b.label));
	});
	function nameOf(v: string): string {
		if (v === 'Anime') return t('discover.searchFilters.anime');
		return [...GENRES.movie, ...GENRES.show].find((g) => g.en === v)?.name ?? v;
	}

	function show() {
		draft = { ...value, genres: [...value.genres], without: [...value.without] };
		mode = value.yearFrom && value.yearFrom !== value.yearTo ? 'range' : value.yearTo && !value.yearFrom ? 'range' : 'one';
		fromText = value.yearFrom ? String(value.yearFrom) : '';
		toText = value.yearTo && mode === 'range' ? String(value.yearTo) : '';
		open = true;
	}
	function year(s: string): number | null {
		const n = Number(s.trim());
		return s.trim() && Number.isInteger(n) && n >= 1870 && n <= 2100 ? n : null;
	}
	const fromBad = $derived(fromText.trim() !== '' && year(fromText) === null);
	const toBad = $derived(mode === 'range' && toText.trim() !== '' && year(toText) === null);
	function apply() {
		if (fromBad || toBad) return;
		let from = year(fromText);
		let to = mode === 'one' ? from : year(toText);
		if (from && to && from > to) [from, to] = [to, from];
		let min = draft.minRating;
		let max = draft.maxRating;
		if (min && max && min > max) [min, max] = [max, min];
		onchange({ ...draft, yearFrom: from, yearTo: to, minRating: min, maxRating: max });
		open = false;
	}
	function clear() {
		onchange(noFilters());
		open = false;
	}
	const modes = $derived([{ value: 'one', label: t('discover.searchFilters.oneYear') }, { value: 'range', label: t('discover.searchFilters.range') }]);
	const steps = [1, 2, 3, 4, 5, 6, 7, 8, 9];
</script>

<Button variant={count ? 'primary' : 'secondary'} size="sm" icon="sliders" onclick={show} data-testid="search-filters-open">
	{t('discover.searchFilters.button')}{#if count}<span class="n" aria-hidden="true">{count}</span><span class="sr-only">{t('discover.searchFilters.set', { n: count })}</span>{/if}
</Button>

<Sheet bind:open title={t('discover.searchFilters.title')} size="sm">
	<form class="filters" onsubmit={(e) => { e.preventDefault(); apply(); }} data-testid="search-filters">
		<fieldset>
			<legend class="h3">{t('discover.searchFilters.years')}</legend>
			<SegmentedControl options={modes} value={mode} label={t('discover.searchFilters.years')} testid="search-filters-mode" onchange={(v) => (mode = v === 'range' ? 'range' : 'one')} />
			<div class="pair" class:one={mode === 'one'}>
				<Field id="sf-from" label={mode === 'one' ? t('discover.searchFilters.year') : t('discover.searchFilters.from')} error={fromBad ? t('discover.searchFilters.badYear') : undefined}>
					<input id="sf-from" class="input" inputmode="numeric" autocomplete="off" placeholder={mode === 'one' ? '1985' : '1970'} maxlength="4" bind:value={fromText} aria-invalid={fromBad} data-testid="search-filters-from" />
				</Field>
				{#if mode === 'range'}
					<Field id="sf-to" label={t('discover.searchFilters.to')} error={toBad ? t('discover.searchFilters.badYear') : undefined}>
						<input id="sf-to" class="input" inputmode="numeric" autocomplete="off" placeholder={String(thisYear)} maxlength="4" bind:value={toText} aria-invalid={toBad} data-testid="search-filters-to" />
					</Field>
				{/if}
			</div>
		</fieldset>
		<fieldset>
			<legend class="h3">{t('discover.searchFilters.ratingRange')}</legend>
			<div class="pair">
				<Field id="sf-rmin" label={t('discover.searchFilters.from')}>
					<select id="sf-rmin" class="input" value={String(draft.minRating ?? '')} onchange={(e) => (draft.minRating = Number(e.currentTarget.value) || null)} data-testid="search-filters-rmin">
						<option value="">{t('discover.searchFilters.any')}</option>
						{#each steps as n (n)}<option value={String(n)}>{n}</option>{/each}
					</select>
				</Field>
				<Field id="sf-rmax" label={t('discover.searchFilters.to')}>
					<select id="sf-rmax" class="input" value={String(draft.maxRating ?? '')} onchange={(e) => (draft.maxRating = Number(e.currentTarget.value) || null)} data-testid="search-filters-rmax">
						<option value="">{t('discover.searchFilters.any')}</option>
						{#each steps.slice(1) as n (n)}<option value={String(n)}>{n}</option>{/each}
					</select>
				</Field>
			</div>
			<p class="muted note">{t('discover.searchFilters.ratingNote')}</p>
		</fieldset>
		<fieldset>
			<legend class="h3">{t('discover.searchFilters.genres')}</legend>
			<p class="muted note" id="sf-genres-note">{t('discover.searchFilters.genresNote')}</p>
			<div class="chips" data-testid="search-filters-genres">
				{#each genres as g (g.value)}
					{@const s = genreState(draft, g.value)}
					<Chip label={g.label} selected={s === 'in'} excluded={s === 'out'} icon={s === 'in' ? 'check' : s === 'out' ? 'x' : undefined} describedby="sf-genres-note" onclick={() => (draft = stepGenre(draft, g.value))} />
				{/each}
			</div>
		</fieldset>
		<div class="actions">
			<Button variant="secondary" onclick={clear} data-testid="search-filters-clear">{t('discover.searchFilters.clear')}</Button>
			<Button variant="primary" type="submit" data-testid="search-filters-apply">{t('discover.searchFilters.show')}</Button>
		</div>
	</form>
</Sheet>

<style>
	.n { margin-inline-start: 6px; font-variant-numeric: tabular-nums; }
	.filters { display: grid; gap: 20px; }
	fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: 10px; min-width: 0; }
	legend { padding: 0; margin-bottom: 10px; }
	.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; align-items: start; }
	.pair.one { grid-template-columns: 1fr; max-width: calc(50% - 6px); }
	.pair input, .pair select { width: 100%; }
	.pair > :global(.field) { margin: 0; }
	.note { margin: 0; font: var(--t-footnote); }
	.chips { display: flex; flex-wrap: wrap; gap: 8px; }
	.actions { display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; }
</style>
