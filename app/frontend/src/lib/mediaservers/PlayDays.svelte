<!-- Plays over time as one row of bars. The line above names the picked bar, the busiest one at first; arrow keys move it. -->
<script lang="ts">
	import { date, duration } from '#lib/core/format.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { playSteps, type PlayDay } from './play-days.ts';

	let { days, from, through, count }: { days: PlayDay[]; from: string; through: string; count: (n: number) => string } = $props();

	const chart = $derived(playSteps(days, from, through));
	const most = $derived(Math.max(1, ...chart.bars.map((b) => b.plays)));
	const title = $derived(t('settings.mediaServers.playback.plays.' + chart.step));
	let picked = $state('');
	const at = $derived.by(() => {
		const i = chart.bars.findIndex((b) => b.day === picked);
		return i < 0 ? Math.max(0, chart.bars.findIndex((b) => b.plays === most)) : i;
	});
	const shown = $derived(chart.bars[at]);
	const line = (b: PlayDay) => [date(b.day), count(b.plays), duration(b.watch_ms / 1000)].join(' · ');

	function key(e: KeyboardEvent & { currentTarget: HTMLElement }) {
		const ahead = getComputedStyle(e.currentTarget).direction === 'rtl' ? 'ArrowLeft' : 'ArrowRight';
		const last = chart.bars.length - 1;
		const step = e.key === ahead || e.key === 'ArrowUp' ? 1 : e.key.startsWith('Arrow') ? -1 : 0;
		const next = e.key === 'Home' ? 0 : e.key === 'End' ? last
			: step ? Math.min(last, Math.max(0, at + step)) : -1;
		if (next < 0) return;
		e.preventDefault();
		picked = chart.bars[next].day;
	}
</script>

{#if chart.bars.length > 1}
	<section class="tp-sheet" data-testid="playback-days">
		<div class="head">
			<h3>{title}</h3>
			<p class="muted" aria-hidden="true">{line(shown)}</p>
		</div>
		<div class="bars" role="slider" tabindex="0" aria-label={title} aria-valuemin={0} aria-valuemax={chart.bars.length - 1} aria-valuenow={at} aria-valuetext={line(shown)} onkeydown={key}>
			{#each chart.bars as bar (bar.day)}
				<div class="slot" role="presentation" class:on={bar.day === shown.day} onpointerenter={() => (picked = bar.day)} onpointerdown={() => (picked = bar.day)}>
					<span style="height: {(bar.plays / most) * 100}%"></span>
				</div>
			{/each}
		</div>
		<div class="ends muted" aria-hidden="true"><span>{date(chart.bars[0].day)}</span><span>{date(chart.bars[chart.bars.length - 1].day)}</span></div>
	</section>
{/if}

<style>
	section { padding: var(--s-4); min-width: 0; background: var(--surface-1); border: 1px solid var(--line); border-radius: var(--r-panel); }
	.head { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; gap: 0 var(--s-3); }
	h3 { font: var(--t-headline); }
	.head p, .ends { font: var(--t-footnote); margin: 0; min-height: 1.4em; font-variant-numeric: tabular-nums; }
	.bars { display: flex; height: 120px; margin-top: var(--s-3); border-bottom: 1px solid var(--line); touch-action: pan-y; }
	.bars:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.slot { flex: 1 1 0; min-width: 0; display: flex; align-items: flex-end; justify-content: center; padding-inline: 1px; }
	.slot span { width: 100%; max-width: 24px; background: var(--accent-fill); border-radius: 4px 4px 0 0; }
	.slot.on { background: var(--surface-2); }
	.ends { display: flex; justify-content: space-between; margin-top: var(--s-1); }
	@media (forced-colors: active) { .slot span { background: CanvasText; } }
</style>
