<script lang="ts">
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { dropIn, dropOut } from '../core/transitions.ts';
	import type { Kind } from './library.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	type Props = {
		selecting: boolean;
		phone: boolean;
		kind: Kind;
		busy: boolean;
		pickedCount: number;
		pickedIds: number[];
		shownCount: number;
		allPicked: boolean;
		copyPicksCount: number;
		phoneActs: MenuItem[];
		/** The picked titles added for later (#1527), offered Download now. */
		laterIds?: number[];
		downloadNow?: (ids: number[]) => void;
		moveItems: MenuItem[];
		rulesItems: MenuItem[];
		musicItems?: MenuItem[];
		/** Shows: Follow the naming setting / On / Off for their season folders. */
		folderItems?: MenuItem[];
		tagsItems: MenuItem[];
		pickAll: () => void;
		setKeep: (ids: number[], keep: boolean) => void;
		searchTitles: (ids: number[]) => void;
		reviewCopies: () => void;
		renameTitles: (ids: number[]) => void;
		relinkTitles: (ids: number[]) => void;
		relinkOn?: boolean;
		askDelete: (ids: number[]) => void;
		stopSelecting: () => void;
	};
	let { selecting, phone, kind, busy, pickedCount, pickedIds, shownCount, allPicked, copyPicksCount, phoneActs, moveItems, rulesItems, musicItems = [], folderItems = [], tagsItems, pickAll, setKeep, searchTitles, laterIds = [], downloadNow, reviewCopies, renameTitles, relinkTitles, relinkOn = true, askDelete, stopSelecting }: Props = $props();
	// Phones: the actions open as a bottom sheet with full-size rows, not a dropdown over the list and the tab bar.
	let sheetOpen = $state(false);
	type Act = Extract<MenuItem, { label: string; kind?: 'item' }>;
	// Runs of entries without an icon (the quality rules) show as one wrapped group of choices.
	const groups = $derived.by(() => {
		const out: ({ kind: 'one'; item: MenuItem } | { kind: 'chips'; items: Act[] })[] = [];
		for (const item of phoneActs) {
			const plain = item.kind !== 'separator' && item.kind !== 'heading' && !item.icon;
			const last = out[out.length - 1];
			if (plain && last?.kind === 'chips') last.items.push(item as Act);
			else if (plain) out.push({ kind: 'chips', items: [item as Act] });
			else out.push({ kind: 'one', item });
		}
		return out;
	});
	function run(item: Extract<MenuItem, { label: string; kind?: 'item' }>) {
		if (item.disabled) return;
		sheetOpen = false;
		item.onselect?.();
	}
</script>

{#if selecting}
	<div class="select-bar" data-unsaved role="toolbar" aria-label={t('mediafiles.select.selected')} data-testid="select-bar" in:dropIn out:dropOut>
		<span class="count" aria-live="polite">{t('mediafiles.select.count', { n: pickedCount })}</span>
		{#if !phone}<Button variant="plain" size="md" onclick={pickAll}>{allPicked ? t('mediafiles.select.none') : t('mediafiles.select.all', { n: shownCount })}</Button>{/if}
		<span class="bar-gap"></span>
		{#if phone}
			<IconButton icon="more" variant="tinted" label={t('mediafiles.select.actions')} onclick={() => (sheetOpen = true)} data-testid="select-actions" />
		{:else}
			{#if laterIds.length && downloadNow}<Button variant="primary" size="md" icon="download" disabled={busy} onclick={() => downloadNow(laterIds)} data-testid="select-download-now">{t('mediafiles.select.downloadNow', { n: laterIds.length })}</Button>{/if}
			<Button size="md" icon="bellOn" disabled={busy || !pickedCount} onclick={() => setKeep(pickedIds, true)}>{t('mediafiles.select.keep')}</Button>
			<Button size="md" icon="bell" disabled={busy || !pickedCount} onclick={() => setKeep(pickedIds, false)}>{t('mediafiles.select.stopKeeping')}</Button>
			{#if moveItems.length > 1}<Menu label={t('mediafiles.select.moveLabel')} variant="button" text={t('mediafiles.select.move')} icon="folder" items={moveItems} width={260} placement="above" portal />{/if}
			{#if kind === 'artist' && musicItems.length}<Menu label={t('mediafiles.select.musicDefaults')} variant="button" text={t('mediafiles.select.musicDefaults')} icon="music" items={musicItems} width={300} placement="above" portal />{/if}
			{#if kind === 'show' && folderItems.length}<span class="bar-menu" title={t('shows.page.seasonFolders')} data-testid="select-season-folders"><Menu label={t('shows.page.seasonFolders')} variant="button" items={folderItems} width={260} placement="above" portal>{#snippet trigger()}<Icon name="folder" size={16} /><span>{t('shows.page.seasonFolders')}</span>{/snippet}</Menu></span>{/if}
			{#if rulesItems.length}<Menu label={t('mediafiles.select.qualityLabel')} variant="button" text={t('mediafiles.select.quality')} icon="star" items={rulesItems} width={220} placement="above" portal />{/if}
			<Menu label={t('mediafiles.select.tags')} variant="button" text={t('mediafiles.select.tags')} icon="tag" items={tagsItems} width={200} placement="above" portal />
			<Button size="md" icon="search" disabled={busy || !pickedCount} onclick={() => searchTitles(pickedIds)}>{t('mediafiles.select.searchNow')}</Button>
			<Button size="md" icon="pencil" disabled={busy || !pickedCount} onclick={() => renameTitles(pickedIds)} data-testid="select-rename">{t('library.rename.title')}</Button>
			{#if relinkOn}<Button size="md" icon="folder" disabled={busy || !pickedCount} onclick={() => relinkTitles(pickedIds)} data-testid="select-relink">{t('mediafiles.bulk.relink')}</Button>{/if}
			{#if kind === 'movie'}<Button size="md" icon="copy" disabled={busy || !copyPicksCount} onclick={reviewCopies} data-testid="select-find-copy">{t('mediafiles.select.findCopy')}</Button>{/if}
		{/if}
		<Button variant="destructive" size="md" icon="trash" disabled={busy || !pickedCount} onclick={() => askDelete(pickedIds)} data-testid="select-delete">{t('mediafiles.select.remove')} {pickedCount || ''}</Button>
		<IconButton icon="x" label={t('mediafiles.select.stop')} onclick={stopSelecting} />
	</div>
{/if}

{#if phone}
	<Sheet bind:open={sheetOpen} title={t('mediafiles.select.count', { n: pickedCount })} description={t('mediafiles.select.actions')} size="sm">
		<div class="acts" data-testid="select-sheet">
			{#each groups as g, i (i)}
				{#if g.kind === 'chips'}
					<div class="picks">
						{#each g.items as item, j (j)}<button type="button" class="pick" disabled={item.disabled} onclick={() => run(item)}>{item.label}</button>{/each}
					</div>
				{:else}
				{@const item = g.item}
				{#if item.kind === 'separator'}
					<div class="sep" role="separator"></div>
				{:else if item.kind === 'heading'}
					<div class="heading">{item.label}</div>
				{:else}
					<button type="button" class="act" class:danger={item.destructive} disabled={item.disabled} onclick={() => run(item)}>
						<span class="ic">{#if item.icon}<Icon name={item.icon} size={20} />{/if}</span><span class="lbl">{item.label}</span>
					</button>
				{/if}
				{/if}
			{/each}
		</div>
	</Sheet>
{/if}

<style>
	.bar-menu { display: contents; }
	.select-bar { position: sticky; bottom: 16px; z-index: 20; container-type: inline-size; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 6px; margin-top: 8px; padding: 10px 12px; border-radius: var(--r-panel); background: color-mix(in srgb, var(--sheet-a) 90%, transparent); -webkit-backdrop-filter: blur(16px); backdrop-filter: blur(16px); box-shadow: var(--shadow-card), inset 0 1px 0 rgb(255 255 255 / 6%), 0 8px 28px color-mix(in srgb, var(--shade, #000) 25%, transparent); }
	/* Narrow: the bar's buttons fold to their icons (Remove keeps its word), the toolbar's own trick. */
	@container (max-width: 1000px) {
		.select-bar :global(.ui-btn.secondary > span), .select-bar :global(.trigger.button > span), .select-bar :global(.trigger.button > svg:last-child) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
		.select-bar :global(.ui-btn.secondary), .select-bar :global(.trigger.button) { width: 36px; padding-inline: 0; justify-content: center; }
	}
	/* Phones: the bar stays above the bottom tab bar and the safe area. */
	@media (max-width: 767px) { .select-bar { bottom: calc(var(--tabbar, 56px) + env(safe-area-inset-bottom, 0px) + 8px); } }
	@media (max-width: 639px) { .select-bar { flex-wrap: nowrap; } .select-bar .bar-gap { flex: 1 1 0; min-width: 0; } }
	.select-bar > :global(.ui-ibtn:last-child) { order: -1; }
	/* A little tighter, so the whole bar stays on one line beside an open side menu. */
	.select-bar :global(.ui-btn.md), .select-bar :global(.trigger.button) { padding-inline: 11px; }
	.select-bar :global(.ui-btn.plain) { padding-inline: 6px; }
	.select-bar .count { padding: 0 8px; font: var(--t-subhead); font-weight: 600; font-variant-numeric: tabular-nums; }
	.bar-gap { flex: 1 1 auto; }
	/* Phone action sheet: 48px rows, icons in one column, headings lined up with the labels. */
	.acts { display: flex; flex-direction: column; margin-inline: -10px; }
	.act { display: flex; align-items: center; gap: 14px; min-height: 48px; padding-inline: 10px; border-radius: var(--r-card); color: var(--text); font: var(--t-body); text-align: start; }
	.act:active:not(:disabled) { background: var(--surface-3); }
	.act:focus-visible { outline: none; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.act:disabled { opacity: var(--disabled-opacity); }
	.act.danger { color: var(--fail-text); }
	.ic { width: 24px; flex: none; display: grid; place-items: center; color: var(--text-muted); }
	.lbl { flex: 1; min-width: 0; padding-block: 12px; overflow-wrap: break-word; }
	.sep { height: 1px; margin: 6px 10px; background: var(--line); }
	.picks { display: flex; flex-wrap: wrap; gap: 8px; padding: 6px 10px 8px 48px; }
	.pick { max-width: 100%; min-height: 44px; padding: 10px 16px; overflow-wrap: anywhere; text-align: start; border-radius: var(--r-btn); background: var(--surface-3); color: var(--text); font: var(--t-callout); font-weight: 600; }
	.pick:active:not(:disabled) { background: var(--line-strong); }
	.pick:focus-visible { outline: none; box-shadow: 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.pick:disabled { opacity: var(--disabled-opacity); }
	.heading { padding: 12px 10px 4px 48px; color: var(--text-muted); font: var(--t-footnote); font-weight: 600; }
</style>
