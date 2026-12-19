<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Live status at the right of the status tabs: a Speed track (Down, Up, optional limit) and a Storage track (free space, today, time left).
	import Icon from '#lib/ui/Icon.svelte';
	import { reviewWord, timeWords } from './status-views.ts';
	import type { Snippet } from 'svelte';

	interface Props {
		down: string;
		up: string;
		eta: string;
		free: string;
		today: string;
		session?: string;
		review: number;
		onreview: () => void;
		more: Snippet;
		limit?: string;
		/** When set, the Speed pills form the button that opens the speed limit. */
		onlimit?: () => void;
		/** Address of the Held files page (Held and Turned down); empty for someone who only watches. */
		held?: string;
		/** In the bar row: the speed shows only while something moves (or a limit is set), and Held files, free space and time left move into the More popover. */
		bar?: boolean;
		/** The bar is short on room: hide the speed. */
		hs?: boolean;
		idle?: boolean;
	}
	let { down, up, eta, free, today, session = '', review, onreview, more, limit = '', onlimit, held = '', bar = false, hs = false, idle = false }: Props = $props();

	const time = $derived(timeWords(eta));
	const timeTip = $derived(eta ? t('downloads.status.untilDone', { eta }) : t('downloads.status.nothingDownloading'));
</script>

{#snippet num(text: string)}{#key text}<b class="tk">{text}</b>{/key}{/snippet}

<div class="st" class:bar data-testid="dl-stat">
	{#snippet speeds()}
		<span class="sg sp dn" data-testid="sb-down"><span class="sl">{t('downloads.pf.down')}</span><span class="n" data-testid="dl-speed">{@render num(`↓ ${down}`)}</span></span>
		{#if up}<span class="sg sp x" data-testid="sb-up"><span class="sl">{t('downloads.pf.up')}</span><span class="n" data-testid="dl-up">{@render num(`↑ ${up}`)}</span></span>{/if}
		{#if limit}<span class="sg x cap" data-testid="sb-limit"><Icon name="gauge" size={13} /><span class="sr-only">{t('downloads.list.limitSr')} </span><span class="n">{limit}</span></span>{/if}
	{/snippet}
	{#if !(bar && (hs || (idle && !limit)))}
	{#if onlimit}
		<button type="button" class="t tb" onclick={onlimit} title={limit ? t('downloads.list.limitChange', { speed: limit }) : t('downloads.list.setLimit')} data-testid="dl-speed-limit"><span class="sr-only">{t('downloads.list.speedSr')} </span>{@render speeds()}{#if !limit}<span class="sr-only">. {t('downloads.list.setLimit')}</span>{/if}</button>
	{:else}
		<span class="t" role="group" aria-label={t('downloads.status.speed')}>{@render speeds()}</span>
	{/if}
	{/if}
	{#if held}<a class="t hl" href={held} title={t('downloads.all.held')} aria-label={t('downloads.all.held')} data-testid="dl-held-link"><span class="sg"><Icon name="waiting" size={13} /><span class="sl">{t('downloads.all.held')}</span></span></a>{/if}
	{#if !bar && (free || today || session || eta)}
	<span class="t" role="group" aria-label={t('downloads.status.storage')}>
		{#if free}<span class="sg mp" data-testid="sb-free"><span class="ml"><span class="n">{@render num(free)}</span> <span class="sl">{t('downloads.status.free')}</span></span></span>{/if}
		{#if today}<span class="sg x k1" data-testid="sb-today"><span class="sl">{t('downloads.day.today')}</span><span class="n">{@render num(today)}</span></span>
		{:else if session}<span class="sg x k1" data-testid="sb-today"><span class="sl">{t('downloads.more.session')}</span><span class="n">{@render num(session)}</span></span>{/if}
		{#if eta}<span class="sg x k2" title={timeTip} data-testid="sb-time"><span class="sr-only">{t('downloads.status.timeLeftSr')} </span><span class="n tm">{@render num(time)}</span></span>{/if}
	</span>
	{/if}
	{#if review}<button type="button" class="rv x" onclick={onreview} data-testid="dl-need" title={t('downloads.status.openReview')}><i aria-hidden="true"></i>{reviewWord(review)}</button>{/if}
	<span class="mr x" data-testid="sb-more">{@render more()}</span>
</div>

<style>
	.st { display: flex; flex: 1 0 auto; align-items: center; justify-content: flex-end; gap: 6px; min-width: 0; height: 100%; margin: 0 0 0 16px; padding: 0; white-space: nowrap; color: var(--text); font-variant-numeric: tabular-nums; }
	.st * { margin: 0; }
	.st.bar { flex: none; background: none; border-radius: var(--r-btn); height: 44px; margin: 0; gap: 2px; }
	.st.bar .t, .st.bar .mr { height: 44px; padding: 0; background: none; box-shadow: none; }
	.st.bar .sg { height: 44px; }
	.st.bar .mr :global(button) { width: 44px; height: 44px; border-radius: var(--r-btn); color: var(--text); }
	.st.bar .mr :global(svg) { width: 20px; height: 20px; }

	.t { display: inline-flex; flex: none; align-items: center; gap: 2px; height: 36px; box-sizing: border-box; padding: 2px; border-radius: var(--r-btn); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.sg { position: relative; display: inline-flex; align-items: center; flex: none; gap: 6px; height: 32px; box-sizing: border-box; padding: 0 12px; border-radius: calc(var(--r-btn) - 2px); color: color-mix(in srgb, var(--text) 76%, var(--bg)); font: var(--t-footnote); white-space: nowrap; cursor: default; transition: background-color 200ms var(--ease-out), color 200ms var(--ease-out), box-shadow 300ms var(--ease-out); }
	.sg:hover { color: var(--text); background: color-mix(in srgb, var(--surface-3) 55%, transparent); }
	.sl { color: inherit; }
	.tb { border: 0; margin: 0; font: inherit; color: inherit; cursor: pointer; }
	.tb .sg { cursor: pointer; }
	.tb:hover .sg { color: var(--text); background: color-mix(in srgb, var(--surface-3) 55%, transparent); }
	.tb:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.hl { color: inherit; text-decoration: none; }
	.hl .sg { cursor: pointer; }
	.hl:hover .sg { color: var(--text); background: color-mix(in srgb, var(--surface-3) 55%, transparent); }
	.hl:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.hl :global(svg) { flex: none; }
	/* Phones open Held files from the All downloads menu of the phone bar; every wider screen keeps the pill (icon only on narrow rows). */
	@media (max-width: 640px) { .hl { display: none; } }
	.cap :global(svg) { flex: none; }
	.sg .n { color: inherit; font-weight: 600; font-variant-numeric: tabular-nums; }
	.sg .n :global(b) { font-weight: inherit; }
	.dn .n { color: color-mix(in srgb, var(--ok) 45%, var(--text)); }

	.sp .n { display: inline-block; min-width: 7.2ch; text-align: right; }
	.mp .n { display: inline-block; min-width: 5.5ch; text-align: right; }
	.sg[data-testid='sb-today'] .n { display: inline-block; min-width: 5.5ch; text-align: right; }
	.tm { display: inline-block; min-width: 7ch; text-align: right; }

	.mp { flex-direction: column; justify-content: center; align-items: stretch; gap: 3px; }
	.ml { line-height: 1; }

	.rv { display: inline-flex; flex: none; align-items: center; gap: 6px; height: 36px; padding: 0 12px; border: 0; border-radius: var(--r-btn); background: color-mix(in srgb, var(--fail) 14%, transparent); color: var(--fail-text); font: var(--t-footnote); font-weight: 600; cursor: pointer; transition: background-color 160ms var(--ease-out); }
	.rv i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
	.rv:hover { background: color-mix(in srgb, var(--fail) 22%, transparent); }
	.rv:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.mr { display: inline-flex; flex: none; height: 36px; box-sizing: border-box; padding: 2px; border-radius: var(--r-btn); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.mr :global(button) { width: 32px; height: 32px; min-width: 0; padding: 0; border: 0; border-radius: calc(var(--r-btn) - 2px); background: transparent; box-shadow: none; color: color-mix(in srgb, var(--text) 76%, var(--bg)); transition: background-color 200ms var(--ease-out), color 200ms var(--ease-out); }
	.mr :global(button:hover), .mr :global(button[aria-expanded='true']) { background: color-mix(in srgb, var(--surface-3) 55%, transparent); color: var(--text); }
	.mr :global(svg) { width: 15px; height: 15px; }

	.tk { display: inline-block; animation: tick 220ms var(--ease-out, ease-out); }
	@keyframes tick { from { opacity: 0.4; transform: translateY(3px); } to { opacity: 1; transform: none; } }
	@media (prefers-reduced-motion: reduce) { .tk { animation: none; } .sg, .rv { transition: none; } }

	/* Narrow rows drop the lesser pills; they stay in the More menu. */
	@container tr (max-width: 1180px) { .k1 { display: none; } }
	@container tr (max-width: 980px) { .k2 { display: none; } }
	/* Phones keep only the Down pill and free space, pinned to the right edge while the tabs scroll. */
	@container tr (max-width: 880px) {
		.st { position: sticky; right: 0; z-index: 1; flex: none; margin-left: 8px; padding-left: 14px; gap: 4px; background: linear-gradient(90deg, transparent, var(--bg) 14px); }
		.x { display: none; }
		.sg { padding: 0 10px; }
		.sl { display: none; }
	}
</style>
