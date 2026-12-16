<script lang="ts">
	// A collection's movies the Library lacks, under its heading in Group by collection (#1203): dimmed posters, each with Add (Request for people who ask), Add all, and Keep complete.
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { posterSrc } from '#lib/ui/library-art.ts';
	import { discoverCard, type ExploreCard } from '#lib/ui/title-cards.ts';
	import { detailPath, to } from '#lib/core/paths.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { MissingParts } from './collections.ts';

	interface Flow {
		live: (c: ExploreCard) => ExploreCard;
		action: (c: ExploreCard) => 'add' | 'ask' | null;
		busy: (c: ExploreCard) => boolean;
		open: (c: ExploreCard, act: 'add' | 'ask') => Promise<void>;
		askAll: (name: string, cards: ExploreCard[]) => void;
	}
	interface Props {
		name: string;
		info: MissingParts | undefined;
		flow: Flow | undefined;
		/** Keep complete, shown to people who manage the Library; undefined hides it. */
		keep?: boolean;
		onkeep?: (on: boolean) => void;
	}
	let { name, info, flow, keep, onkeep }: Props = $props();

	const cards = $derived((info?.parts ?? []).map((p) => (flow ? flow.live(discoverCard(p, 'missing')) : discoverCard(p, 'missing'))));
	const open = $derived(flow ? cards.filter((c) => !c.titleId && flow.action(c)) : []);
	const adds = $derived(open.some((c) => flow?.action(c) === 'add'));
</script>

<div class="sm" data-testid="series-missing">
	<div class="sm-top">
		{#if !info}
			<span class="sm-note">{t('mediafiles.missing.loading')}</span>
		{:else if info.unread}
			<span class="sm-note">{t('mediafiles.missing.unread')}</span>
		{:else if info.parts.length || info.coming}
			<span class="sm-note">{t('mediafiles.missing.count', { n: info.parts.length })}{#if info.coming}{` · ${t('mediafiles.missing.coming', { n: info.coming })}`}{/if}</span>
			{#if open.length >= 2}<Button size="sm" onclick={() => flow?.askAll(name, open)} data-testid="series-add-all">{t(adds ? 'requests.addAll.button' : 'requests.askAll.button')}</Button>{/if}
		{/if}
		{#if keep !== undefined && onkeep}
			<button type="button" class="sm-keep" role="switch" aria-checked={keep} title={t('mediafiles.missing.keepHint')} onclick={() => onkeep?.(!keep)} data-testid="series-keep">
				<span class="sm-switch" class:on={keep} aria-hidden="true"></span>{t('mediafiles.missing.keep')}
			</button>
		{/if}
	</div>
	{#if cards.length}
		<ul class="sm-strip" aria-label={t('mediafiles.missing.count', { n: cards.length })}>
			{#each cards as c (c.key)}
				{@const act = c.titleId ? null : flow?.action(c)}
				<li class="sm-card" class:done={!!c.titleId || !!c.status}>
					<a class="sm-art" href={to(detailPath('movie', c.ref?.slice(5) ?? ''))} aria-label={c.year ? `${c.name} (${c.year})` : c.name}>
						{#if c.image}<img src={posterSrc(c.image, 96)} alt="" loading="lazy" width="96" height="144" />{:else}<span class="sm-blank"><Icon name="image" size={22} /></span>{/if}
					</a>
					<span class="sm-name" title={c.name}>{c.name}</span>
					{#if c.titleId}<span class="sm-state"><Icon name="check" size={13} />{t('requests.addAll.added')}</span>
					{:else if act}<Button size="sm" variant={act === 'add' ? 'secondary' : 'plain'} busy={flow?.busy(c)} onclick={() => flow?.open(c, act)}>{act === 'add' ? t('discover.search.add') : t('discover.titlePage.request')}</Button>
					{:else if c.year}<span class="sm-state">{c.year}</span>{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.sm { display: flex; flex-direction: column; gap: 10px; padding: 0 16px 14px; background: var(--surface-2); }
	.sm-top { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; }
	.sm-note { color: var(--text-muted); font: var(--t-footnote); }
	.sm-keep { display: inline-flex; align-items: center; gap: 8px; margin-left: auto; padding: 4px 0; border: 0; background: none; color: var(--text); font: var(--t-footnote); cursor: pointer; }
	.sm-switch { position: relative; width: 30px; height: 18px; border-radius: calc(9px * var(--radius-scale, 1)); background: var(--line); transition: background 0.15s; }
	.sm-switch::after { content: ''; position: absolute; top: 2px; left: 2px; width: 14px; height: 14px; border-radius: 50%; background: var(--surface); transition: transform 0.15s; }
	.sm-switch.on { background: var(--accent); }
	.sm-switch.on::after { transform: translateX(12px); }
	.sm-strip { display: flex; gap: 12px; margin: 0; padding: 2px 0 4px; overflow-x: auto; list-style: none; scroll-snap-type: x proximity; }
	.sm-card { display: flex; flex: 0 0 96px; flex-direction: column; gap: 6px; scroll-snap-align: start; }
	.sm-art { display: block; width: 96px; aspect-ratio: 2 / 3; overflow: hidden; border-radius: var(--r-card, 8px); background: var(--surface); }
	.sm-art img, .sm-blank { display: grid; place-items: center; width: 100%; height: 100%; object-fit: cover; color: var(--text-muted); }
	.sm-card:not(.done) .sm-art img { opacity: 0.55; filter: grayscale(0.6); transition: opacity 0.15s, filter 0.15s; }
	.sm-card:not(.done) .sm-art:hover img, .sm-card:not(.done) .sm-art:focus-visible img { opacity: 1; filter: none; }
	.sm-name { overflow: hidden; font: var(--t-caption); white-space: nowrap; text-overflow: ellipsis; }
	.sm-state { display: inline-flex; align-items: center; gap: 4px; color: var(--text-muted); font: var(--t-caption); }
	@media (prefers-reduced-motion: reduce) { .sm-switch, .sm-switch::after, .sm-art img { transition: none; } }
</style>
