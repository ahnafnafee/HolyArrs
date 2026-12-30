<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// The slim strip on top of History: how many failed this week and why, with one button that shows them. It reads its own week of problems, so the page's search and Filter never change its numbers.
	import { onMount, untrack } from 'svelte';
	import Button from '#lib/ui/Button.svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { EventFeed } from './history-feed.svelte.ts';
	import { groupDownloads, type HistoryFilter } from './history.ts';
	import { tabKinds } from './history-tabs.ts';
	import { failedWhy, type FailedWhy } from './history-failed.ts';
	import { dirQuery, readSearch, whenFrom, rowStep } from './history-search.ts';

	/** True once the strip knows whether it shows, so the list under it can appear at its final place. */
	let { ready = $bindable(false) }: { ready?: boolean } = $props();
	const week: HistoryFilter = { from: whenFrom(7), hideFeed: true, groups: [], limit: 200, offset: 0 };
	const kinds = tabKinds('problems');
	const feed = new EventFeed(200);
	const reload = () => feed.load({ ...week, from: whenFrom(7) }, kinds);
	$effect(() => {
		if (feed.loaded) ready = true;
	});
	onMount(() => {
		untrack(reload);
		// A slow answer holds the list back for half a second at most.
		const late = setTimeout(() => (ready = true), 500);
		const stop = feed.watch(reload);
		return () => {
			clearTimeout(late);
			stop();
			ready = false;
		};
	});

	// The words for each group of failedWhy.
	const label: Record<FailedWhy, () => string> = {
		rules: () => t('downloads.hfail.rules'),
		mismatch: () => t('downloads.hfail.mismatch'),
		decide: () => t('downloads.hfail.decide'),
		download: () => t('downloads.hfail.download'),
		import: () => t('downloads.hfail.import'),
		indexer: () => t('downloads.hfail.indexer'),
		subs: () => t('downloads.hfail.subtitles'),
		other: () => t('downloads.hfail.other')
	};
	type Why = { key: FailedWhy; label: string };

	const groups = $derived.by(() => {
		const by = new Map<string, { why: Why; n: number }>();
		for (const r of groupDownloads(feed.events)) {
			if (!rowStep(r).failed) continue;
			const key = failedWhy(r);
			const why = { key, label: label[key]() };
			const g = by.get(why.key);
			if (g) g.n++;
			else by.set(why.key, { why, n: 1 });
		}
		return [...by.values()].sort((a, b) => b.n - a.n);
	});
	const total = $derived(groups.reduce((n, g) => n + g.n, 0));
	const already = $derived(readSearch(page.url.searchParams).steps.includes('failed'));
	const show = () => void goto(page.url.pathname + dirQuery(page.url.searchParams, { step: 'failed' }), { replace: true, reset: false });
</script>

{#if total > 0}
	<section class="fs" aria-label={t(total === 1 ? 'downloads.hfail.one' : 'downloads.hfail.many', { n: total })} data-testid="history-failed">
		<span class="d" aria-hidden="true"></span>
		<b>{t(total === 1 ? 'downloads.hfail.one' : 'downloads.hfail.many', { n: total })}</b>
		<span class="why">{groups.map((g) => `${g.why.label} ${g.n}`).join(' · ')}</span>
		{#if !already}<Button variant="secondary" size="sm" iconAfter="chevronRight" data-testid="history-show-failed" onclick={show}>{t('downloads.hfail.show')}</Button>{/if}
	</section>
{/if}

<style>
	.fs { display: flex; align-items: center; gap: 12px; min-height: 52px; margin: 0 0 18px; padding: 8px 14px; border-radius: 14px; background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.d { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--fail); }
	b { flex: none; font: 600 15px/1.2 var(--font-ui); color: var(--text); white-space: nowrap; }
	.why { min-width: 0; color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); }
	.fs > :global(.ui-btn) { flex: none; margin-inline-start: auto; border-radius: var(--r-btn); }
	/* A phone has no room beside the count, so the reasons take their own line under it. */
	@media (max-width: 767px) { .fs { flex-wrap: wrap; row-gap: 6px; } .why { order: 1; flex: 1 0 100%; } }
</style>
