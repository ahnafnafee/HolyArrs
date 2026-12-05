<!-- Titles the chosen people finished watching, biggest first. It only suggests: each one is removed through the usual delete sheet, which the owner confirms. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { bytes, ago } from '#lib/core/format.ts';
	import { to } from '#lib/core/paths.ts';
	import Button from '#lib/ui/Button.svelte';
	import DeleteSheet from './DeleteSheet.svelte';
	import { cleanupQuery, watchedLine, type WatchedCleanup, type WatchedTitle } from './watched-cleanup.ts';

	let list = $state<WatchedCleanup | null>(null);
	let days = $state(30);
	let picked = $state<string[]>([]);
	let error = $state('');
	let removing = $state<WatchedTitle | null>(null);
	let sheetOpen = $state(false);
	const line = $derived(watchedLine(list));

	onMount(() => void read('?days=30'));

	async function read(q: string) {
		try {
			list = await api.get<WatchedCleanup>('/library/watched-cleanup' + q);
			days = list.days;
			picked = list.people.filter((p) => p.chosen).map((p) => p.key);
			error = '';
		} catch (e) {
			error = message(e);
		}
	}

	function refresh() {
		const q = cleanupQuery(Math.max(0, Math.round(days || 0)), picked, list?.people ?? []);
		if (q) void read(q);
		else if (list) list = { ...list, found: [] };
	}

	function toggle(key: string, on: boolean) {
		picked = on ? [...picked, key] : picked.filter((k) => k !== key);
		refresh();
	}

	function removed() {
		if (list && removing) list.found = list.found.filter((f) => f.id !== removing?.id);
		removing = null;
	}
</script>

{#if list?.enabled && list.people.length}
	<section class="tp-sheet cleanup" data-testid="watched-cleanup">
		<header>
			<h2 class="fh">{t('library.stats.cleanup')}</h2>
			<p class="hint">{t('library.stats.cleanupDesc')}</p>
		</header>
		<div class="filters">
			<label class="days"><span>{t('library.stats.cleanupDays')}</span><input class="input" type="number" min="0" max="3650" inputmode="numeric" bind:value={days} onchange={refresh} data-testid="cleanup-days" /></label>
			<fieldset>
			<legend>{t('library.stats.cleanupWho')}</legend>
			{#each list.people as p (p.key)}
				<label class="who"><input type="checkbox" checked={picked.includes(p.key)} onchange={(e) => toggle(p.key, e.currentTarget.checked)} /><span>{p.name}<small class="muted">{p.server}</small></span></label>
			{/each}
			</fieldset>
		</div>
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
		{#if !picked.length}<p class="hint">{t('library.stats.cleanupNobody')}</p>{:else if line}<p class="hint" aria-live="polite" data-testid="cleanup-line">{line}</p>{/if}
		{#if picked.length && list.found.length}
			<ul>
				{#each list.found as x (x.id)}
					<li data-testid="cleanup-found">
						<div class="what"><div class="title"><a href={to(`/library/${x.id}`)}><b>{x.name}</b></a>{#if x.year}<span class="muted">({x.year})</span>{/if}</div><span class="xs muted">{t('library.stats.cleanupLast', { ago: ago(x.last_watched_at), size: bytes(x.bytes) })}</span></div>
						<Button variant="destructive" type="button" onclick={() => { removing = x; sheetOpen = true; }}>{t('library.stats.cleanupRemove')}</Button>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/if}
{#if removing}
	<DeleteSheet bind:open={sheetOpen} titleId={removing.id} name={removing.name} kind={removing.kind} ondone={removed} />
{/if}

<style>
	.cleanup { display: grid; gap: var(--s-4); min-width: 0; margin-top: var(--s-4); padding: clamp(12px, 2vw, 24px); }
	header { display: grid; gap: var(--s-1); }
	header :is(h2, p), .cleanup > p { margin: 0; }
	.filters { display: flex; flex-wrap: wrap; align-items: flex-start; gap: var(--s-3) var(--s-6); }
	.days { display: grid; justify-items: start; gap: var(--s-1); }
	.days input { width: 6em; }
	fieldset { border: 0; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: var(--s-1) var(--s-3); min-width: 0; }
	legend { padding: 0; margin-bottom: var(--s-1); }
	.who { display: inline-flex; align-items: flex-start; gap: 8px; overflow-wrap: anywhere; }
	.who input { flex: none; }
	.who small { display: block; font: var(--t-footnote); }
	ul { margin: 0; padding: 0; list-style: none; }
	li { display: flex; align-items: center; justify-content: space-between; gap: var(--s-3); padding: var(--s-2) 0; border-top: 1px solid var(--line); min-width: 0; }
	.what { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
	.title { display: flex; flex-wrap: wrap; gap: 0 6px; }
	.title a:hover { text-decoration: underline; }
	li :global(button) { flex: none; }
</style>
