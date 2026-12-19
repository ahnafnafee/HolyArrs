<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// The slim strip on top of History: how many failed this week and why, with one button that shows them. It reads its own week of problems, so the page's search and Filter never change its numbers.
	import { onMount, untrack } from 'svelte';
	import Button from '#lib/ui/Button.svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { EventFeed } from './history-feed.svelte.ts';
	import { groupDownloads, type HistoryFilter, type HistoryRow } from './history.ts';
	import { fineCheck, tabKinds } from './history-tabs.ts';
	import { dirQuery, readSearch, whenFrom, rowStep } from './history-search.ts';

	const week: HistoryFilter = { from: whenFrom(7), hideFeed: true, groups: [], limit: 200, offset: 0 };
	const kinds = tabKinds('problems');
	const feed = new EventFeed(200);
	const reload = () => feed.load({ ...week, from: whenFrom(7) }, kinds);
	onMount(() => {
		untrack(reload);
		return feed.watch(reload);
	});

	// Why a row failed, in a few plain groups.
	type Why = { key: string; label: string };
	const whys: { re: RegExp; why: () => Why }[] = [
		{ re: /^(stopped_looking|import_rejected)$/, why: () => ({ key: 'rules', label: t('downloads.hfail.rules') }) },
		{ re: /^needs_decision$/, why: () => ({ key: 'decide', label: t('downloads.hfail.decide') }) },
		{ re: /^download_/, why: () => ({ key: 'download', label: t('downloads.hfail.download') }) },
		{ re: /^(import_failed|file_hold_failed)$/, why: () => ({ key: 'import', label: t('downloads.hfail.import') }) },
		{ re: /^search_failed$/, why: () => ({ key: 'indexer', label: t('downloads.hfail.indexer') }) },
		{ re: /^subtitle_/, why: () => ({ key: 'subs', label: t('downloads.hfail.subtitles') }) }
	];
	const other = (): Why => ({ key: 'other', label: t('downloads.hfail.other') });
	function whyOf(row: HistoryRow): Why {
		const bad = row.events.find((e) => whys.some((w) => w.re.test(e.Kind)) && !fineCheck(e))?.Kind ?? row.head.Kind;
		return (whys.find((w) => w.re.test(bad)) ?? { why: other }).why();
	}

	const groups = $derived.by(() => {
		const by = new Map<string, { why: Why; n: number }>();
		for (const r of groupDownloads(feed.events)) {
			if (!rowStep(r).failed) continue;
			const why = whyOf(r);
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
		<span class="sp"></span>
		{#if !already}<Button variant="secondary" size="sm" iconAfter="chevronRight" data-testid="history-show-failed" onclick={show}>{t('downloads.hfail.show')}</Button>{/if}
	</section>
{/if}

<style>
	.fs { display: flex; align-items: center; gap: 12px; min-height: 52px; margin: 0 0 18px; padding: 0 14px; border-radius: 14px; background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.d { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--wait); }
	b { flex: none; font: 600 15px/1.2 var(--font-ui); color: var(--text); white-space: nowrap; }
	.why { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font: 500 13px/1.3 var(--font-ui); }
	.sp { flex: 1; }
	.fs > :global(.ui-btn) { flex: none; border-radius: var(--r-btn); }
	@media (max-width: 767px) { .why { display: none; } }
</style>
