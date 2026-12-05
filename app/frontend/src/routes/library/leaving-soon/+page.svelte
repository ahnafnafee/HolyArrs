<script lang="ts">
	import PageLoader from '#lib/ui/PageLoader.svelte';
	import Poster from '#lib/ui/Poster.svelte';
	import Button from '#lib/ui/Button.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { titleArt, LibraryToolPage } from '#lib/mediafiles/index.ts';
	import { daysUntil, whyWords, type LeavingTitle } from '#lib/mediafiles/index.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api, message } from '#lib/core/api.ts';
	import { bytes, date } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';

	// Leaving soon: titles clean-up rules picked, soonest first. Owners and admins can Keep one; everyone else sees what to watch before it goes.

	let titles = $state<LeavingTitle[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let art = $state<Map<number, string>>(new Map());
	const canKeep = $derived(session.can('users'));

	async function load() {
		try {
			titles = (await api.get<{ titles: LeavingTitle[] }>('/library/leaving-soon')).titles;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}
	onMount(() => {
		void load();
		void titleArt().then((m) => (art = m));
	});

	async function keep(x: LeavingTitle) {
		try {
			await api.put(`/titles/${x.id}/keep`, { keep: true });
			titles = titles.filter((y) => y.id !== x.id);
			toasts.push(t('mediafiles.cleanup.kept'), 'ok');
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		}
	}
</script>

<svelte:head><title>{t('mediafiles.cleanup.leavingSoon')} · HolyArrs</title></svelte:head>

<LibraryToolPage title={t('mediafiles.cleanup.leavingSoon')} count={loaded && titles.length ? String(titles.length) : ''}>
{#if error}
	<LoadError hasData={false} message={error} onretry={load} />
{:else}
<PageLoader loading={!loaded} label={t('mediafiles.cleanup.loading')}>
	<p class="note">{canKeep ? t('mediafiles.cleanup.leavingNoteStaff') : t('mediafiles.cleanup.leavingNote')}</p>
{#if titles.length === 0}
	<EmptyState icon="clock" title={t('mediafiles.cleanup.leavingNone')} />
{:else}
	<div class="tp-sheet">
		<ul class="tp-rows">
			{#each titles as x (x.id)}
				{@const left = daysUntil(x.leaves_at)}
				<li class="row-item" data-testid="leaving-title">
					<span class="tp-art" style="--poster-ratio: 2 / 3"><Poster src={art.get(x.id)} name={x.name} /></span>
					<div class="grow">
						<span><a class="name" href={to(`/library/${x.id}`)}>{x.name}</a>{#if x.year}<span class="muted">{` (${x.year})`}</span>{/if}</span>
						<span class="tp-sub">{t('mediafiles.cleanup.leavesOn', { date: date(x.leaves_at) })} · {bytes(x.bytes)}</span>
						{#if canKeep}<span class="tp-sub">{whyWords(x.why)}</span>{/if}
					</div>
					<span class="left" class:soon={left <= 1}>{t('mediafiles.cleanup.daysLeft', { n: left })}</span>
					{#if canKeep}<Button size="sm" onclick={() => keep(x)} data-testid="leaving-keep">{t('mediafiles.cleanup.keep')}</Button>{/if}
				</li>
			{/each}
		</ul>
	</div>
{/if}
</PageLoader>
{/if}
</LibraryToolPage>

<style>
	.note { margin: 0 0 12px; color: var(--text-muted); font: var(--t-footnote); }
	.row-item { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
	.grow { flex: 1; min-width: 0; display: grid; gap: 2px; font: var(--t-callout); }
	.name { color: var(--text); font-weight: 600; text-decoration: none; overflow-wrap: anywhere; }
	.name:hover { text-decoration: underline; text-underline-offset: 3px; }
	.left { flex: none; font: var(--t-footnote); color: var(--text-muted); font-variant-numeric: tabular-nums; }
	.left.soon { color: var(--warn-text, var(--text)); }
</style>
