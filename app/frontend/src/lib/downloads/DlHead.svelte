<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu from '#lib/ui/Menu.svelte';
	import { COL, MAX_W, MIN_W } from './columns.ts';
	import type { createColumns } from './columns-grid.svelte.ts';
	// Column header row of the downloads list: sort, resize, reorder and the select-all box.
	let { cols, watch, list, picked, onall, onclear }: { cols: ReturnType<typeof createColumns>; watch: boolean; list: { id: number }[]; picked: Set<number>; onall: () => void; onclear: () => void } = $props();
</script>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="dline chead" data-testid="dl-colhead" oncontextmenu={cols.headMenu}>
	<span class="hk">{#if !watch}<input type="checkbox" class="hpk" checked={list.length > 0 && picked.size === list.length} indeterminate={picked.size > 0 && picked.size < list.length} aria-label={t('downloads.list.selectAll')} title={t('downloads.list.selectAllTitle')} onchange={() => (picked.size === list.length ? onclear() : onall())} data-testid="dl-head-pick" />{/if}</span>
	{#each cols.vis as id (id)}
		{@const c = COL[id]}
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		{@const so = cols.layout.sort?.id === id ? cols.layout.sort : undefined}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<span class="ch" class:fixed={!!c.fixed} class:moving={cols.ghost?.id === id} class:sorted={!!so} data-col={id} data-testid="dl-head" role={id === 'swarm' ? 'group' : 'button'} aria-label={cols.headName(id, so)} tabindex={id === cols.vis[0] ? 0 : -1} onpointerdown={(e) => cols.headDown(e, id)} onclick={(e) => { if (e.detail === 0) cols.sortBy(id); }} onkeydown={(e) => cols.headKey(e, id)} title={t('downloads.list.headTitle')}>{#if id === 'proto' && !cols.srcName}<span class="lbl"><span class="sr">{t('downloads.col.proto')}</span><Icon name="plug" size={15} /></span>{:else if id === 'poster'}<span class="lbl"><span class="sr">{t('downloads.col.poster')}</span><Icon name="image" size={15} /></span>{:else if id === 'kind' && !cols.kindWide}<span class="lbl"><span class="sr">{t('downloads.col.kind')}</span><Icon name="grid" size={15} /></span>{:else if id !== 'swarm'}<span class="lbl">{c.label}</span>{/if}{#if id === 'swarm'}<span class="facets" role="group" aria-label={t('downloads.list.swarmSort')}>{#each cols.FACETS as f (f.id)}<button type="button" class="fc" class:on={so?.facet === f.id} aria-pressed={so?.facet === f.id} tabindex="-1" onpointerdown={(e) => e.stopPropagation()} onclick={(e) => { e.stopPropagation(); cols.sortBy('swarm', f.id); }} data-testid="dl-facet-{f.id}">{f.label}{#if so?.facet === f.id}<span class="sbar" class:desc={so.desc} aria-hidden="true" data-testid="dl-sort"></span>{/if}</button>{/each}</span>{:else if so}<span class="sbar" class:desc={so.desc} aria-hidden="true" data-testid="dl-sort"></span>{/if}{#if !c.fixed}<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions --><span class="grip" role="separator" aria-orientation="vertical" aria-label={t('downloads.list.resize', { label: c.label })} aria-valuenow={cols.wOf(id)} aria-valuemin={cols.heads[id] ?? MIN_W} aria-valuemax={MAX_W} tabindex="0" title={t('downloads.list.gripTitle')} data-testid="dl-grip" data-grip={id} onpointerdown={(e) => cols.grab(e, id)} ondblclick={() => cols.fitOne(id)} onkeydown={(e) => cols.nudge(e, id)}></span>{/if}</span>
	{/each}
	<span></span>
	<span class="cm"><Menu label={t('downloads.col.columns')} icon="more" width={180} items={[{ label: t('downloads.list.columnsMenu'), icon: 'more', onselect: cols.fromMenu }, { label: t('downloads.list.resetColumns'), icon: 'refresh', onselect: cols.resetAll }]} /></span>
	{#if cols.lineX !== null}<span class="ins" style="left: {cols.lineX}px" data-testid="dl-insert" aria-hidden="true"></span>{/if}
</div>
<style>
	.ch[data-col='proto']:has(:global(svg)), .ch[data-col='kind']:has(:global(svg)) { justify-content: center; }
	.ch[data-col='proto'] .lbl, .ch[data-col='kind'] .lbl { display: flex; }
	.ch[data-col='poster'] { justify-content: center; } .ch[data-col='poster'] .lbl { display: flex; }
	@media (min-width: 641px) {
		.ch[data-col='proto']:has(:global(svg)) .lbl, .ch[data-col='poster'] .lbl, .ch[data-col='kind']:has(:global(svg)) .lbl { transform: translateX(calc(var(--gap) / 2 - 4px)); }
	}
	.ch[data-col='proto'] .lbl { overflow: visible; text-overflow: clip; }
	.hk { position: relative; align-self: stretch; display: flex; align-items: center; }
	.hpk { width: 16px; height: 16px; margin: 0 0 0 4px; accent-color: var(--accent); cursor: pointer; }
	.hpk:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.dline { display: grid; grid-template-columns: var(--tpl); align-items: center; column-gap: var(--gap); height: max(54px, calc(var(--pi, 26px) * 1.5 + 6px)); }
	@media (min-width: 641px) { .dline { box-sizing: border-box; padding-inline: 10px; } }
	@media (min-width: 641px) {
		.dline:not(.chead) > [data-col] { min-width: 0; overflow: hidden; }
	}
	:global(html.col-resizing), :global(html.col-resizing *) { cursor: col-resize !important; user-select: none !important; }
	/* The header row is exactly 28px so every divider stays inside it. */
	.chead { grid-template-rows: minmax(0, 1fr); position: relative; height: 40px; border-bottom: 1px solid var(--line); color: color-mix(in srgb, var(--text) 78%, transparent); font: var(--t-caption); font-size: 12px; font-weight: 600; }
	.chead:hover { background: none; }
	.ch { position: relative; align-self: stretch; display: flex; align-items: center; min-width: 0; }
	.ch { cursor: grab; user-select: none; touch-action: none; }
	.ch.moving { opacity: 0.4; }
	.ins { position: absolute; top: 2px; bottom: 2px; width: 2px; margin-left: -1px; border-radius: calc(1px * var(--radius-scale, 1)); background: var(--accent); pointer-events: none; z-index: 4; }
	.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	.sbar { position: absolute; left: 0; right: calc(4px - var(--gap)); bottom: 0; height: 2px; border-radius: calc(1px * var(--radius-scale, 1)); background: var(--info); }
	.sbar.desc { background: var(--fail); }
	.ch.sorted .lbl { color: var(--text); }
	.lbl { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.grip { position: absolute; top: 0; bottom: 0; right: calc(-1 * var(--gap) - 3px); width: 12px; cursor: col-resize; touch-action: none; border-radius: calc(3px * var(--radius-scale, 1)); z-index: 3; }
	.grip::after { content: ''; position: absolute; left: 5px; top: 0; bottom: 0; width: 1px; background: transparent; transition: background var(--dur-fast) var(--ease-out); }
	.chead:hover .grip::after { background: var(--line-strong); }
	.grip:hover::after, .grip:focus-visible::after, .grip:global(.drag)::after { background: var(--accent); width: 2px; }
	.grip:focus-visible { outline: none; }
	.cm { display: flex; justify-content: flex-end; }
	.dline :global(.num) { text-align: start; font-variant-numeric: tabular-nums; }
	.grip:active::after { background: var(--accent); width: 2px; }
		.chead { display: none; }
	.dline { grid-template-columns: 8px 36px minmax(0, 1fr) 40px auto 44px; grid-template-areas: 'tg post nm nm nm mn' 'tg post st bar time mn'; grid-template-rows: auto 18px; column-gap: 10px; row-gap: 2px; height: auto; min-height: 64px; padding: 4px 12px 4px 0; box-sizing: border-box; align-items: center; -webkit-touch-callout: none; -webkit-user-select: none; user-select: none; -webkit-tap-highlight-color: transparent; transition: background-color 160ms var(--ease-out), transform 160ms var(--ease-out); }
		.dline:global([data-pressing]) { transform: scale(0.985); background: color-mix(in srgb, var(--text) 7%, transparent); transition-duration: 450ms; }
		.dline > [data-col] { display: none; }
		.dline > [data-col='poster'] { display: block; grid-area: post; align-self: start; }
		.dline > [data-col='title'] { display: flex; grid-area: nm; }
		.dline > [data-col='progress'] { display: flex; grid-area: bar; }
		.dline > [data-col='status'] { display: flex; grid-area: st; }
		.dline > [data-col='time'] { display: block; grid-area: time; }
		.dline > [data-col='title'] { flex-direction: column; justify-content: center; gap: 1px; min-width: 0; }
		.dline > [data-col='time'] { justify-self: end; color: var(--text-muted); font: var(--t-footnote); }
	.dline > [data-col='bin'] { display: flex; grid-area: mn; align-self: center; justify-content: center; }
		.dline > [data-col='poster'] { width: 36px; height: 54px; }
		.dline > [data-col='status'] { font: 400 12px/16px var(--font-ui); }
		.dline > [data-col='time'] { font-variant-numeric: tabular-nums; white-space: nowrap; }
		.dline > [data-col='progress'] { height: 4px; align-self: center; }
		:global(.tin) .chead { background: color-mix(in srgb, var(--surface-3) 70%, var(--surface-2)); border-bottom-color: var(--line-strong); }
	.facets { display: grid; grid-template-columns: 42px 42px auto; column-gap: 4px; align-items: center; justify-content: start; }
	.fc { position: relative; justify-self: start; padding: 0; border: 0; background: none; color: var(--text-muted); font: var(--t-caption); cursor: pointer; }
	.fc.on { color: var(--text); font-weight: 600; }
	.fc:focus-visible { outline: none; box-shadow: var(--focus-ring); border-radius: calc(3px * var(--radius-scale, 1)); }
	.fc .sbar { right: 0; bottom: -7px; }
	.hk { display: flex !important; align-items: center; justify-content: center; min-width: 28px; padding: 0 !important; }
		.hk .hpk { margin: 0; translate: none; transform: none; }
	.ch[data-col='poster'] .lbl { transform: translateX(calc(var(--gap) / 2 + 0.5px)); }
</style>
