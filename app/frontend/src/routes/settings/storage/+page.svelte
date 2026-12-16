<script lang="ts">
	import { embedded } from '#lib/ui/embedded.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { bytes } from '#lib/core/format.ts';
	import { COLORS, percent, slices, type PartId, type StoragePart, type StorageReport } from '#lib/storage/index.ts';

	// Shown inside Maintenance, this page leaves the tab title to it.
	const inner = embedded();
	let report = $state<StorageReport | null>(null);
	let error = $state('');
	let busy = $state('');
	// How far back a clear reaches, per part (0 clears the whole part).
	let range = $state<Record<string, number>>({});

	const ranges = [1, 3, 7, 30, 0];
	const keepChoices = [0, 7, 14, 30, 90, 180, 365];
	const arcs = $derived(slices(report?.parts ?? []));
	const R = 52;
	const C = 2 * Math.PI * R;

	const name = (id: PartId) => t(`settings.storage.part.${id}`);
	const about = (id: PartId) => t(`settings.storage.about.${id}`);
	const rangeWord = (d: number) => (d === 0 ? t('settings.storage.everything') : d === 1 ? t('settings.storage.lastDay') : t('settings.storage.lastDays', { n: d }));
	const keepWord = (d: number) => (d === 0 ? t('settings.thisApp.forever') : d === 365 ? t('settings.thisApp.oneYear') : t('settings.thisApp.days', { n: d }));
	const mbWord = (mb: number) => (mb === 0 ? t('settings.storage.noLimit') : mb >= 1024 ? `${mb / 1024} GB` : `${mb} MB`);

	async function load() {
		try {
			report = await api.get<StorageReport>('/storage');
			error = '';
		} catch (e) {
			error = message(e);
		}
	}
	onMount(load);

	async function save(body: Record<string, number>) {
		busy = 'limits';
		try {
			report = await api.put<StorageReport>('/storage/limits', body);
			toasts.push(t('settings.storage.limitSaved'), 'ok');
		} catch (e) {
			toasts.push(t('settings.storage.couldntSave'), 'fail', { body: message(e) });
			await load();
		} finally {
			busy = '';
		}
	}

	async function clearPart(p: StoragePart) {
		const days = range[p.id] ?? 1;
		const text = days === 0 ? t('settings.storage.confirmAll', { part: name(p.id) }) : t('settings.storage.confirmDays', { part: name(p.id), when: rangeWord(days) });
		if (!(await ask(text, { yes: t('settings.storage.clear'), danger: true }))) return;
		busy = p.id;
		try {
			const r = await api.post<{ cleared: number }>('/storage/clear', { part: p.id, days });
			toasts.push(t('settings.storage.cleared', { n: r.cleared }), 'ok');
			await load();
		} catch (e) {
			toasts.push(t('settings.storage.couldntClear'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}

	async function shrink() {
		busy = 'compact';
		try {
			await api.post('/storage/compact');
			toasts.push(t('settings.storage.shrunk'), 'ok');
			await load();
		} catch (e) {
			toasts.push(t('settings.storage.couldntShrink'), 'fail', { body: e instanceof ApiError && e.status === 507 ? t('settings.storage.noRoom') : message(e) });
		} finally {
			busy = '';
		}
	}
</script>

<svelte:head>{#if !inner}<title>{t('core.settings.storage.label')} · HolyArrs</title>{/if}</svelte:head>

<PageHeader title={t('settings.storage.title')} subtitle={t('settings.storage.subtitle')} />

{#if !report && !error}
	<SkSettings rows={2} />
{:else if !report}
	<LoadError hasData={false} message={error} onretry={load} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}

	<section class="card" aria-labelledby="h-use" data-testid="storage-chart">
		<h2 id="h-use" class="h2">{t('settings.storage.using')}</h2>
		<div class="chart">
			<svg viewBox="0 0 140 140" class="donut" role="img" aria-label={t('settings.storage.chartLabel', { total: bytes(report.total) })}>
				<circle cx="70" cy="70" r={R} class="track" />
				{#each arcs as a (a.id)}
					<circle cx="70" cy="70" r={R} class="arc" stroke={a.color} stroke-dasharray="{Math.max(a.share * C - 1.5, 0.5)} {C}" stroke-dashoffset={-a.start * C} transform="rotate(-90 70 70)" />
				{/each}
				<text x="70" y="68" text-anchor="middle" class="big">{bytes(report.total)}</text>
				<text x="70" y="86" text-anchor="middle" class="sub">{t('settings.storage.total')}</text>
			</svg>
			<ul class="legend">
				{#each report.parts as p (p.id)}
					{@const share = report.total > 0 ? p.bytes / report.total : 0}
					<li>
						<i style="background: {COLORS[p.id]}" aria-hidden="true"></i>
						<span class="grow">{name(p.id)}</span>
						<span class="muted xs">{percent(share)}%</span>
						<b class="num">{bytes(p.bytes)}</b>
					</li>
				{/each}
			</ul>
		</div>
		{#if report.disk_free >= 0}<p class="xs muted free">{t('settings.storage.diskFree', { free: bytes(report.disk_free) })}</p>{/if}
	</section>

	{#each report.parts as p (p.id)}
		<section class="card" id="part-{p.id}" aria-labelledby="h-{p.id}" data-testid="storage-part-{p.id}">
			<div class="head">
				<i class="dot" style="background: {COLORS[p.id]}" aria-hidden="true"></i>
				<h2 id="h-{p.id}" class="h2 grow">{name(p.id)}</h2>
				<b class="num">{bytes(p.bytes)}</b>
			</div>
			<p class="small muted">{about(p.id)} {#if p.items > 0}<span class="xs">· {t('settings.storage.items', { n: p.items })}</span>{/if}</p>

			<div class="controls">
				{#if p.id === 'metadata'}
					<label class="ctl">
						<span class="xs muted">{t('settings.storage.limit')}</span>
						<select class="input" disabled={busy !== ''} value={report.metadata_mb} onchange={(e) => save({ metadata_mb: Number(e.currentTarget.value) })}>
							{#each report.metadata_mb_choices as mb (mb)}<option value={mb}>{mbWord(mb)}</option>{/each}
						</select>
					</label>
				{:else if p.id === 'artwork'}
					<label class="ctl">
						<span class="xs muted">{t('settings.storage.limit')}</span>
						<select class="input" disabled={busy !== ''} value={report.artwork_gb} onchange={(e) => save({ artwork_gb: Number(e.currentTarget.value) })}>
							{#each report.artwork_gb_choices as gb (gb)}<option value={gb}>{gb} GB</option>{/each}
						</select>
					</label>
				{:else if p.id === 'history'}
					<label class="ctl">
						<span class="xs muted">{t('settings.storage.keepRoutine')}</span>
						<select class="input" disabled={busy !== ''} value={report.history_routine_days} onchange={(e) => save({ history_routine_days: Number(e.currentTarget.value) })}>
							{#each keepChoices as d (d)}<option value={d}>{keepWord(d)}</option>{/each}
						</select>
					</label>
				{/if}

				{#if p.clearable}
					<div class="ctl clearer">
						<label>
							<span class="xs muted">{t('settings.storage.clearWhat')}</span>
							<select class="input" aria-label={t('settings.storage.clearWhat')} value={range[p.id] ?? 1} onchange={(e) => (range[p.id] = Number(e.currentTarget.value))}>
								{#each ranges as d (d)}<option value={d}>{rangeWord(d)}</option>{/each}
							</select>
						</label>
						<Button type="button" variant="secondary" icon="trash" disabled={busy !== '' || p.items === 0} aria-busy={busy === p.id} onclick={() => clearPart(p)}>{t('settings.storage.clear')}</Button>
					</div>
				{/if}
			</div>
		</section>
	{/each}

	<section class="card" id="shrink" aria-labelledby="h-shrink">
		<div class="head">
			<h2 id="h-shrink" class="h2 grow">{t('settings.storage.reclaim')}</h2>
			<b class="num">{bytes(report.reclaimable)}</b>
		</div>
		<p class="small muted">{t('settings.storage.reclaimAbout')}</p>
		<div class="controls">
			<Button type="button" variant="secondary" disabled={busy !== '' || report.reclaimable < 1 << 20} aria-busy={busy === 'compact'} onclick={shrink}>{t('settings.storage.shrink')}</Button>
		</div>
	</section>
{/if}

<style>
	.chart { display: flex; align-items: center; gap: var(--s-6); flex-wrap: wrap; margin-top: var(--s-3); }
	.donut { width: 168px; height: 168px; flex: none; }
	.donut .track { fill: none; stroke: var(--surface-2); stroke-width: 16; }
	.donut .arc { fill: none; stroke-width: 16; stroke-linecap: butt; }
	.donut .big { font: 600 15px var(--font, system-ui); fill: var(--text); }
	.donut .sub { font: 400 9px var(--font, system-ui); fill: var(--text-muted); }
	.legend { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--s-2); flex: 1 1 240px; min-width: 0; }
	.legend li, .head { display: flex; align-items: center; gap: var(--s-3); min-width: 0; }
	.legend i, .dot { width: 12px; height: 12px; border-radius: calc(4px * var(--radius-scale, 1)); flex: none; }
	.num { font-variant-numeric: tabular-nums; white-space: nowrap; }
	.free { margin-top: var(--s-3); }
	.controls { display: flex; flex-wrap: wrap; gap: var(--s-4); align-items: flex-end; margin-top: var(--s-4); }
	.ctl { display: grid; gap: 4px; min-width: 0; }
	.clearer { display: flex; align-items: flex-end; gap: var(--s-3); }
	.clearer label { display: grid; gap: 4px; }
	@media (max-width: 520px) {
		.chart { justify-content: center; }
		.donut { width: 148px; height: 148px; }
		.controls, .clearer { align-items: stretch; }
		.controls { flex-direction: column; }
		.clearer { flex-direction: column; }
		.ctl select { width: 100%; }
	}
</style>
