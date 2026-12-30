<script lang="ts">
	import '#lib/ui/sections.css';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { page } from '$app/state';
	import { ago } from '../core/format.ts';
	import { noteLines, plainVersion, whatsNew, type ReleaseNote } from './update-notice.ts';

	type Update = { on: boolean; version: string; latest?: string; newer: boolean; link?: string; notes?: string; checked_at?: string; problem?: string; no_release?: boolean };
	type Rel = { version: string; date?: string; notes?: string; link?: string };

	let { upd }: { upd: Update | null } = $props();

	const STEP = 3;
	let shown = $state(STEP);
	let open = $state<Record<string, boolean>>({});
	const NOTES = 5;
	let all = $state<Record<string, boolean>>({});

	// Made-up history for dev builds, shown with ?releases=demo.
	const demo: Rel[] = [
		{ version: '1.4.0', date: '2026-10-30', notes: 'Status page with Health, Parts and Jobs.\nRequests page shows live steps for each ask.\nHistory keeps sign-ins and settings changes for a year.' },
		{ version: '1.3.2', date: '2026-10-21', notes: 'Fixed a stuck download that never moved to import.\nFaster first load of Explore.' },
		{ version: '1.3.1', date: '2026-10-14', notes: 'Fixed search for titles with an apostrophe.' },
		{ version: '1.3.0', date: '2026-10-02', notes: 'Music library and artist pages.\nNew free-space check for every library folder.' },
		{ version: '1.2.4', date: '2026-09-20', notes: 'Smaller backups.\nFixed time zones in the calendar.' },
		{ version: '1.2.0', date: '2026-09-04', notes: 'Media server links for Jellyfin and Plex.' },
		{ version: '1.1.0', date: '2026-08-15', notes: 'Subtitles from outside sites.' },
		{ version: '1.0.0', date: '2026-07-30', notes: 'First release.' }
	];
	const isDemo = $derived(import.meta.env.DEV && page.url.searchParams.get('releases') === 'demo');

	const list = $derived<ReleaseNote[]>(isDemo ? demo.map((r) => ({ ...r, lines: noteLines(r.notes) })) : whatsNew(upd));
	const current = $derived(isDemo ? '1.3.2' : upd?.version ? plainVersion(upd.version) : undefined);
	// Call the first row newest only when a check ran and worked.
	const known = $derived(isDemo || !!(upd && upd.on && !upd.problem && !upd.no_release && upd.checked_at));
	const isOpen = (r: ReleaseNote, i: number) => open[r.version] ?? i === 0;
	const isOpenAt = (r: ReleaseNote, i: number) => r.lines.length > 0 && isOpen(r, i);
</script>

{#snippet head(r: ReleaseNote, i: number, notes: boolean)}
	<span class="sx-tx">
		<b class="rv">{plainVersion(r.version)}</b>
		<small>{[i === 0 && known ? t('updates.releases.newest') : '', r.version === current ? t('updates.releases.yours') : '', r.date ? ago(r.date) : '', notes ? (isOpenAt(r, i) ? '' : (r.lines[0] ?? '')) : (r.lines[0] ?? '')].filter(Boolean).join(' \u00b7 ')}</small>
	</span>
	{#if notes}<span class="sx-cv" class:up={isOpenAt(r, i)} aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6" /></svg></span>{/if}
{/snippet}

<section class="sx-sec" aria-labelledby="s-rel" data-testid="whats-new">
	<div class="sx-h"><h2 id="s-rel">{t('updates.releases.title')}</h2>{#if list.length > 1}<span class="sx-nt">{list.length}</span>{/if}</div>

	<div class="sx-card">
		{#if !list.length}<div class="sx-row"><div class="sx-tx"><small>{t('updates.releases.loading')}</small></div></div>{/if}
		<ol class="rels">
			{#each list.slice(0, shown) as r, i (r.version)}
				{@const o = r.lines.length > 0 && isOpen(r, i)}
				{@const full = all[r.version] ?? false}
				<li class="rel" class:open={o}>
					{#if r.lines.length}
						<button type="button" class="rh sx-row" aria-expanded={o} onclick={() => (open[r.version] = !o)}>{@render head(r, i, true)}</button>
					{:else}
						<div class="rh sx-row">{@render head(r, i, false)}</div>
					{/if}
					{#if o}
						<div class="body">
							<ul class="sx-notes">{#each full ? r.lines : r.lines.slice(0, NOTES) as line}<li>{line}</li>{/each}</ul>
							<div class="sx-notes-ft">
								{#if r.lines.length > NOTES}<button type="button" class="sx-b q" onclick={() => (all[r.version] = !full)}>{full ? t('music.showLess') : t('music.showAll', { n: r.lines.length })}</button>{/if}
								{#if r.link}<a class="sx-b q" href={r.link} target="_blank" rel="noopener noreferrer">{t('updates.releases.page')}</a>{/if}
							</div>
						</div>
					{/if}
				</li>
			{/each}
		</ol>
	</div>
	{#if list.length > shown}
		<div class="sx-more"><button type="button" class="sx-b q" onclick={() => (shown += STEP)}>{t('updates.releases.more', { n: Math.min(STEP, list.length - shown), older: list.length - shown })}</button></div>
	{:else if shown > STEP}
		<div class="sx-more"><button type="button" class="sx-b q" onclick={() => (shown = STEP)}>{t('updates.releases.fewer')}</button></div>
	{/if}
</section>

<style>
	.rels { list-style: none; margin: 0; padding: 0; }
	.rel + .rel { border-top: 1px solid var(--line); }
	.rv { font: 600 15px/1.25 var(--font-ui); font-variant-numeric: tabular-nums; }
	.rel .body { border-top: 1px solid var(--line); background: color-mix(in srgb, var(--text) 3%, transparent); padding-top: 12px; }
	.rel :global(.sx-notes) { padding-top: 0; }
</style>
