<script lang="ts">
	import { untrack } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Sheet for downloads added outside HolyArrs that could not be matched to one title for sure (never other apps' Usenet categories). Picking a choice adds the title if missing and links the download. Reads only from HolyArrs, no outside lookups.
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { bannerWords, candidateLine, findMatches, type Match, type Matches } from './matches.ts';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { matchBar } from './match-bar.svelte.ts';

	let { refresh = 0, onchange }: { refresh?: number; onchange?: () => void } = $props();

	let data = $state<Matches | null>(null);
	let open = $state(false);
	let busy = $state(0);
	let running = $state(false);
	let later: ReturnType<typeof setTimeout> | undefined;
	$effect(() => {
		if (!open) clearTimeout(later);
		return () => clearTimeout(later);
	});
	const PAGE = 50;
	let shownCount = $state(PAGE);
	const list = $derived(data?.matches ?? []);
	let q = $state('');
	const found = $derived(findMatches(list, q));
	const visible = $derived(found.slice(0, shownCount));
	const count = $derived(data?.counts?.unsure ?? list.length);
	const words = $derived(bannerWords(count));

	// The banner row is gone: the toolbar's match button opens this same sheet.
	$effect(() => {
		matchBar.count = count;
		matchBar.words = words;
		matchBar.open = () => (open = true);
		return () => {
			matchBar.count = 0;
			matchBar.words = '';
			matchBar.open = null;
		};
	});

	// Closed, the page needs only the count (brief=1); the rows and their choices are read when the sheet opens.
	// `shown` keeps the rows through the sheet's exit animation; `full` says data holds the rows.
	let shown = $state(false);
	let full = $state(false);
	let seq = 0;
	async function read(rows = open) {
		const my = ++seq;
		try {
			const d = await api.get<Matches>(rows ? '/downloads/matches' : '/downloads/matches?brief=1');
			if (my !== seq) return;
			// A count-only read during the exit animation keeps the rows on screen.
			if (!rows && shown && data) {
				data = { ...data, counts: d.counts, pending: d.pending };
				return;
			}
			data = d;
			full = rows;
		} catch {
			// A failed read leaves the banner hidden.
		}
	}
	$effect(() => {
		void refresh;
		void read(untrack(() => open));
	});
	$effect(() => {
		if (!open) return;
		shown = true;
		if (!untrack(() => full)) void read(true);
	});

	async function pick(m: Match, body: Record<string, unknown>) {
		busy = m.id;
		try {
			await api.post(`/downloads/matches/${m.id}/pick`, body);
			await read();
			onchange?.();
			if (!list.length) open = false;
		} catch (e) {
			toasts.push(t('downloads.cm.confirmFailed'), 'fail', { body: message(e) });
		} finally {
			busy = 0;
		}
	}
	async function matchNow() {
		running = true;
		try {
			await api.post('/downloads/matches/run');
			toasts.push(t('downloads.cm.matching'), 'info', { body: t('downloads.cm.sure') });
			clearTimeout(later);
			later = setTimeout(() => void read(), 4000);
		} catch (e) {
			toasts.push(t('downloads.cm.startFailed'), 'fail', { body: message(e) });
		} finally {
			running = false;
		}
	}
</script>

<Sheet bind:open title={t('downloads.cm.title')} description={t('downloads.cm.desc')} size="md" onclose={() => { seq++; shown = full = false; shownCount = PAGE; q = ''; }}>
	{#if shown && full}
		{#if list.length > PAGE || q}
			<input class="q" type="search" bind:value={q} oninput={() => (shownCount = PAGE)} placeholder={t('downloads.list.search')} aria-label={t('downloads.list.search')} data-testid="dl-match-search" />
		{/if}
		<ul class="ml" data-testid="dl-match-list">
			{#each visible as m (m.id)}
				<li class="mi">
					<p class="mn" title={m.name}>{m.name}</p>
					{#if m.candidates.length}
						<div class="cs">
							{#each m.candidates as c (c.id)}
								<button type="button" class="cand" disabled={busy === m.id} onclick={() => pick(m, { candidate: c.id })} data-testid="dl-match-pick">
									<span class="cp">{#if c.poster}<img src={c.poster} alt="" loading="lazy" />{/if}</span>
									<span class="cn">{c.name}</span>
									<span class="cy">{candidateLine(c)}</span>
								</button>
							{/each}
						</div>
					{:else}
						<p class="none">{t('downloads.cm.none')}</p>
					{/if}
					<div class="ma">
						<button type="button" class="lk" disabled={busy === m.id} onclick={() => pick(m, { not_media: true })}>{t('downloads.cm.notMedia')}</button>
						<button type="button" class="lk" disabled={busy === m.id} onclick={() => pick(m, { skip: true })}>{t('downloads.cm.skip')}</button>
					</div>
				</li>
			{:else}
				<li class="none">{t(list.length ? 'downloads.hf.noMatch' : 'downloads.cm.every')}</li>
			{/each}
		</ul>
		{#if found.length > visible.length}
			<div class="more">
				<Button variant="plain" onclick={() => (shownCount += PAGE)} data-testid="dl-match-more">{t('downloads.cm.showMore', { shown: visible.length, total: found.length })}</Button>
			</div>
		{/if}
	{/if}
	{#snippet footer()}
		<Button variant="plain" onclick={matchNow} busy={running} disabled={running}>{t('downloads.cm.matchNow')}</Button>
		<Button onclick={() => (open = false)}>{t('downloads.cm.done')}</Button>
	{/snippet}
</Sheet>

<style>
	.cand:focus-visible, .lk:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	.ml { display: flex; flex-direction: column; gap: 18px; margin: 0; padding: 0; list-style: none; }
	.mi { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
	.mn { margin: 0; color: var(--text); font: var(--t-footnote); font-family: var(--font-mono); overflow-wrap: anywhere; }
	.cs { display: grid; grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); gap: 10px; }
	.cand { display: flex; flex-direction: column; gap: 4px; min-width: 0; padding: 6px; border: 1px solid var(--line); border-radius: var(--r-btn); background: var(--surface-1); color: var(--text); text-align: left; cursor: pointer; }
	.cand:hover { background: var(--surface-2); }
	.cand:disabled, .lk:disabled { opacity: 0.6; cursor: default; }
	.cp { display: block; aspect-ratio: 2 / 3; overflow: hidden; border-radius: var(--r-sm); background: var(--surface-3); }
	.cp img { display: block; width: 100%; height: 100%; object-fit: cover; }
	.cn { font: var(--t-footnote); font-weight: 600; overflow-wrap: anywhere; }
	.cy { color: var(--text-muted); font: var(--t-caption); }
	.ma { display: flex; gap: 14px; }
	.lk { min-height: 32px; padding: 0; border: 0; background: none; color: var(--accent-text, var(--accent)); font: var(--t-subhead, var(--t-callout)); cursor: pointer; }
	.none { margin: 0; color: var(--text-muted); font: var(--t-subhead, var(--t-callout)); }
	.q { width: 100%; min-height: 40px; margin: 0 0 16px; padding: 0 12px; border: 1px solid var(--line); border-radius: var(--r-btn); background: var(--surface-1); color: var(--text); font: var(--t-callout); }
	.q:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 2px; }
	@media (max-width: 767px) { .q { font-size: 16px; } }
	.more { display: flex; justify-content: center; margin-top: 14px; }
</style>
