<script lang="ts" module>
	import { reducedMotion } from '#lib/core/motion.ts';
	// Shared across loaders so aria-busy stays on while any one is busy.
	let busyCount = 0;
	function markBusy(on: boolean): void {
		busyCount = Math.max(0, busyCount + (on ? 1 : -1));
		const main = typeof document === 'undefined' ? null : document.getElementById('main');
		if (!main) return;
		if (busyCount) main.setAttribute('aria-busy', 'true');
		else main.removeAttribute('aria-busy');
	}
</script>

<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Shows a calm loader after a short delay and fades the page in when data arrives.
	import { untrack, type Snippet } from 'svelte';
	import OrbitMark from './OrbitMark.svelte';
	import { pageHoldFor, pageLine, pageTimers, PAGE_FADE_MS, type PageStage } from '../core/pageload.ts';

	let {
		loading,
		children,
		status = '',
		label = t('ui.pageLoader.loading'),
		immediate = false,
		cached = false,
		onretry
	}: { loading: boolean; children?: Snippet; status?: string; label?: string; immediate?: boolean; cached?: boolean; onretry?: () => void } = $props();

	let held = $state(false);
	let stage = $state<PageStage>(untrack(() => (loading ? 'hidden' : 'orbit')));
	let start = now();
	let fade = false;
	let content = $state<HTMLElement>();

	const busy = $derived(loading || held);
	const line = $derived(pageLine(stage, status, immediate));

	// Runs before paint so the loader never flashes the old content.
	$effect.pre(() => {
		if (loading) {
			start = now();
			held = false;
			stage = 'hidden';
			const timers = pageTimers(0).map((t) => setTimeout(() => (stage = t.stage), t.at));
			return () => timers.forEach(clearTimeout);
		}
		const wait = untrack(() => pageHoldFor(now() - start, cached));
		fade = untrack(() => stage) !== 'hidden';
		if (!wait) return;
		held = true;
		const t = setTimeout(() => (held = false), wait);
		return () => clearTimeout(t);
	});

	$effect(() => {
		if (!busy) return;
		markBusy(true);
		return () => markBusy(false);
	});

	$effect(() => {
		if (busy || !content || !fade) return;
		fade = false;
		if (reducedMotion()) return;
		for (const el of Array.from(content.children)) el.animate?.([{ opacity: 0 }, { opacity: 1 }], { duration: PAGE_FADE_MS, easing: 'ease-out' });
	});

	// Falls back to Date when performance is missing.
	function now() {
		return typeof performance === 'undefined' ? Date.now() : performance.now();
	}
</script>

{#if busy}
	<div class="pl" class:on={stage !== 'hidden'} data-testid="page-loader" role="progressbar" aria-label={label}>
		{#if stage !== 'hidden'}
			<OrbitMark />
		{/if}
		<p class="line" role="status" aria-live="polite">{line}</p>
		{#if stage === 'reassure'}
			<p class="more">{t('ui.pageLoader.stillWorkingTheServer')}</p>
			<button type="button" class="retry" onclick={() => (onretry ? onretry() : location.reload())}>{t('ui.pageLoader.tryAgain')}</button>
		{/if}
	</div>
{:else}
	<div class="pl-in" bind:this={content}>{@render children?.()}</div>
{/if}

<style>
	.pl {
		min-height: calc(100dvh - var(--topbar-h, 56px) - 96px);
		display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px;
		padding: 24px 16px; text-align: center; color: var(--text-muted);
	}
	.pl.on { animation: pl-in var(--dur-fast) var(--ease-out) both; }
	.pl-in { display: contents; }
	.line { margin: 0; min-height: 1.3em; max-width: min(360px, 80vw); font: var(--t-callout); color: var(--text-muted); }
	.more { margin: 0; max-width: min(360px, 80vw); font: var(--t-footnote); color: var(--text-muted); }
	.retry { min-height: 36px; padding: 0 16px; border-radius: var(--r-btn); background: var(--accent-fill); color: var(--text-on-red); font: var(--t-callout); font-weight: 600; }
	.retry:hover { background: var(--accent-fill-hover); }
	@keyframes pl-in { from { opacity: 0; } }
	@media (prefers-reduced-motion: reduce) {
		.pl.on { animation: none; }
	}
</style>
