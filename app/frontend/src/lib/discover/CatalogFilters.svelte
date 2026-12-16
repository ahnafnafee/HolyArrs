<script lang="ts">
	// The catalog's filter panel. Picks are a draft until Show results.
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { CATALOG_LANGS, MAX_LANG, cyclePick, emptyFilter, type CatalogFilter, type CatalogSort } from './catalog.ts';
	import { langName } from './title-words.ts';
	import type { Genre } from './genres.ts';

	let { open = $bindable(false), value, genres, services = 0, onapply }: { open?: boolean; value: CatalogFilter; genres: Genre[]; services?: number; onapply: (f: CatalogFilter) => void } = $props();

	let draft = $state<CatalogFilter>(emptyFilter());
	$effect(() => {
		if (open) draft = structuredClone($state.snapshot(value));
	});

	const sorts = $derived([
		{ value: 'popular', label: t('discover.catalog.popular') },
		{ value: 'score', label: t('discover.catalog.topScored') },
		{ value: 'newest', label: t('discover.catalog.newest') }
	] as { value: CatalogSort; label: string }[]);
	const langs = $derived(CATALOG_LANGS.map((code) => ({ code, name: langName(code) })).sort((a, b) => a.name.localeCompare(b.name)));
	const scores = Array.from({ length: 11 }, (_, i) => i);

	function genre(id: string) {
		[draft.with, draft.without] = cyclePick(draft.with, draft.without, id);
	}
	function language(code: string) {
		[draft.lang, draft.nolang] = cyclePick(draft.lang, draft.nolang, code, MAX_LANG);
	}
	function apply(f: CatalogFilter) {
		open = false;
		onapply(f);
	}
</script>

<Sheet bind:open title={t('discover.catalog.filters')} description={t('discover.catalog.tapHint')} placement="auto" size="lg">
	<div class="filters" data-testid="catalog-filters">
		<fieldset>
			<legend>{t('discover.catalog.sortBy')}</legend>
			<SegmentedControl options={sorts} value={draft.sort} label={t('discover.catalog.sortBy')} onchange={(s: CatalogSort) => (draft.sort = s)} />
		</fieldset>
		{#if services > 0}
			<fieldset>
				<legend>{t('discover.catalog.whereToWatch')}</legend>
				<div class="chips"><Chip icon="tv" label={t('discover.catalog.onMyServices')} selected={draft.mine} onclick={() => (draft.mine = !draft.mine)} /></div>
			</fieldset>
		{/if}
		<fieldset>
			<legend>{t('discover.explore.genres')}</legend>
			<div class="chips">
				{#each genres as g (g.id)}
					<Chip label={g.name} selected={draft.with.includes(String(g.id))} excluded={draft.without.includes(String(g.id))} onclick={() => genre(String(g.id))} />
				{/each}
			</div>
		</fieldset>
		<div class="ranges">
			<fieldset>
				<legend>{t('discover.catalog.released')}</legend>
				<div class="pair">
					<label>{t('discover.catalog.from')}<input class="input" type="date" bind:value={draft.from} /></label>
					<label>{t('discover.catalog.to')}<input class="input" type="date" bind:value={draft.to} /></label>
				</div>
			</fieldset>
			<fieldset>
				<legend>{t('discover.catalog.score')}</legend>
				<div class="pair">
					<label>{t('discover.catalog.from')}<select class="input" bind:value={draft.min}>{#each scores as n (n)}<option value={n}>{n}</option>{/each}</select></label>
					<label>{t('discover.catalog.to')}<select class="input" bind:value={draft.max}>{#each scores as n (n)}<option value={n}>{n}</option>{/each}</select></label>
				</div>
			</fieldset>
		</div>
		<fieldset>
			<legend>{t('discover.catalog.originalLanguage')}</legend>
			<div class="chips">
				{#each langs as l (l.code)}
					<Chip label={l.name} selected={draft.lang.includes(l.code)} excluded={draft.nolang.includes(l.code)} onclick={() => language(l.code)} />
				{/each}
			</div>
		</fieldset>
	</div>
	{#snippet footer()}
		<Button variant="secondary" onclick={() => apply(emptyFilter())}>{t('discover.catalog.clearAll')}</Button>
		<Button onclick={() => apply($state.snapshot(draft))}>{t('discover.catalog.showResults')}</Button>
	{/snippet}
</Sheet>

<style>
	.filters { display: flex; flex-direction: column; gap: 22px; }
	fieldset { margin: 0; padding: 0; border: 0; min-width: 0; }
	legend { padding: 0; margin-bottom: 10px; font: 600 13px/1.2 var(--font-ui); color: var(--text-2); }
	.chips { display: flex; flex-wrap: wrap; gap: 8px; }
	.ranges { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 22px 18px; }
	.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
	label { display: flex; flex-direction: column; gap: 6px; font: var(--t-footnote); color: var(--text-2); min-width: 0; }
	input, select { min-width: 0; width: 100%; }
</style>
