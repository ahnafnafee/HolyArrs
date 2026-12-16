<script lang="ts">
	// The Status page's Logs tab: what gets written, and the lines to read or download.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import AdminLinkButton from '#lib/ui/AdminLinkButton.svelte';
	import Button from '#lib/ui/Button.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { emptyFilter, levelTone, levelWord, logQuery, pageWords, type LogFilter, type LogPage } from './logs.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { dateTime } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';

	let filter = $state<LogFilter>(emptyFilter());
	let result = $state<LogPage | null>(null);
	let error = $state('');
	let busy = $state(false);
	// The filter the shown lines answer; a quick second change (Level right after Show) must not let an older answer land on top of a newer one.
	let shown = $state('');
	let seq = 0;

	async function load() {
		const mine = ++seq;
		const q = logQuery(filter);
		busy = true;
		try {
			const page = await api.get<LogPage>('/logs?' + q);
			if (mine !== seq) return;
			result = page;
			shown = q;
			error = '';
		} catch (e) {
			if (mine === seq) error = message(e);
		} finally {
			if (mine === seq) busy = false;
		}
	}

	function apply(e?: SubmitEvent) {
		e?.preventDefault();
		filter.offset = 0;
		void load();
	}

	function clear() {
		filter = emptyFilter();
		void load();
	}

	function move(by: number) {
		filter.offset = Math.max(0, filter.offset + by);
		void load();
	}

	// What gets written to the log (not what the viewer shows): error, warn, info or verbose.
	let writeLevel = $state('info');
	let levelBusy = $state(false);
	const isOwner = $derived(session.s.role === 'owner');

	async function loadLevel() {
		try {
			writeLevel = (await api.get<{ log_level?: string }>('/settings/ui')).log_level ?? 'info';
		} catch {
			/* the select keeps Info; the lines below still load */
		}
	}

	async function saveLevel(el: HTMLSelectElement) {
		const was = writeLevel;
		levelBusy = true;
		try {
			writeLevel = (await api.put<{ log_level: string }>('/settings/ui', { log_level: el.value })).log_level;
			toasts.push(t('settings.logs.saved'), 'ok');
		} catch (e) {
			el.value = was;
			toasts.push(t('settings.thisApp.couldntSave'), 'fail', { body: message(e) });
		} finally {
			levelBusy = false;
		}
	}

	onMount(() => {
		filter.q = new URLSearchParams(location.search).get('q') ?? '';
		void loadLevel();
		void load();
	});
</script>

<div class="settings-content logs-view" data-testid="status-logs">
<div class="dl"><AdminLinkButton href={to(`/api/v1/logs/download`)} download>{t('settings.logs.download')}</AdminLinkButton></div>

<SettingsCard title={t('settings.logs.writeTitle')}>
	<div class="field">
		<label for="lg-write">{t('settings.logs.writeLevel')}</label>
		<select id="lg-write" class="input" value={writeLevel} disabled={levelBusy || !isOwner} onchange={(e) => saveLevel(e.currentTarget)}>
			<option value="error">{t('settings.logs.lvError')}</option>
			<option value="warn">{t('settings.logs.lvWarn')}</option>
			<option value="info">{t('settings.logs.lvInfo')}</option>
			<option value="verbose">{t('settings.logs.lvVerbose')}</option>
		</select>
		<p class="small muted">{t('settings.logs.writeHint')}</p>
		{#if !isOwner}<p class="small muted">{t('settings.logs.ownerOnly')}</p>{/if}
	</div>
</SettingsCard>

<form class="card filters" aria-label={t('settings.logs.filter')} onsubmit={apply}>
	<div class="row-fields">
		<Field id="lg-level" label={t('settings.logs.level')}>
			<select id="lg-level" class="input" bind:value={filter.level} onchange={() => apply()}>
				<option value="">{t('settings.logs.every')}</option>
				<option value="warning">{t('settings.logs.warnings')}</option>
				<option value="error">{t('settings.logs.errors')}</option>
			</select>
		</Field>
		<div class="field grow">
			<label for="lg-q">{t('settings.logs.text')}</label>
			<input id="lg-q" class="input" type="search" bind:value={filter.q} placeholder={t('settings.logs.example')} autocomplete="off" />
		</div>
		<Field id="lg-from" label={t('settings.logs.from')}>
			<input id="lg-from" class="input" type="date" bind:value={filter.from} onchange={() => apply()} />
		</Field>
		<Field id="lg-to" label={t('settings.logs.to')}>
			<input id="lg-to" class="input" type="date" bind:value={filter.to} onchange={() => apply()} />
		</Field>
		<div class="go">
			<Button variant="primary" type="submit" disabled={busy} aria-busy={busy}>{t('settings.logs.apply')}</Button>
			<Button type="button" onclick={clear}>{t('settings.logs.clear')}</Button>
		</div>
	</div>
</form>

{#if !result}
	{#if error}
		<LoadError hasData={false} message={error} onretry={load} {busy} />
	{:else}
		<SkSettings rows={3} />
	{/if}
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} {busy} />{/if}
	<div data-testid="log-lines" aria-busy={busy} data-query={shown}>
		<SettingsCard title={t('settings.logs.lines')}>
			<p class="small muted" role="status">{pageWords(result, result.lines.length)}</p>
			{#if result.lines.length}
				<ol class="lines">
					{#each result.lines as l, i (filter.offset + i)}
						<li data-testid="log-line" data-level={l.level}>
							<span class="chip {levelTone(l.level)}">{levelWord[l.level]}</span>
							{#if l.at}<time class="mono xs muted" datetime={l.at}>{dateTime(l.at)}</time>{/if}
							<code class="text">{l.text}</code>
						</li>
					{/each}
				</ol>
				<div class="row" style="margin-top: var(--s-3)">
					<Button variant="secondary" type="button" disabled={filter.offset === 0 || busy} onclick={() => move(-filter.limit)}>{t('settings.logs.newer')}</Button>
					<Button variant="secondary" type="button" disabled={filter.offset + result.lines.length >= result.total || busy} onclick={() => move(filter.limit)}
						>{t('settings.logs.older')}</Button>
				</div>
			{/if}
		</SettingsCard>
	</div>
{/if}
</div>

<style>
	.logs-view { display: grid; grid-template-columns: minmax(0, 1fr); gap: 22px; }
	.dl { display: flex; justify-content: flex-end; }
	/* Filters: one row, small labels above each control, buttons at the end. */
	.filters { padding: 14px 18px !important; }
	.row-fields { display: grid; grid-template-columns: 190px minmax(0, 1fr) 160px 160px auto; gap: 12px; align-items: end; }
	.row-fields > :global(.field) { display: flex !important; flex-direction: column; align-items: stretch !important; gap: 6px; margin: 0 !important; padding: 0 !important; border: 0 !important; box-shadow: none !important; min-width: 0; }
	.row-fields > :global(.field) > :global(label) { color: var(--text-muted) !important; font: 500 12px/1.2 var(--font-ui) !important; }
	.go { display: flex; align-items: center; gap: 4px; padding-bottom: 4px; }
	@media (max-width: 900px) { .row-fields { grid-template-columns: 1fr 1fr; } .row-fields > :global(.grow) { grid-column: 1 / -1; } .go { grid-column: 1 / -1; } }
	/* Lines: level, time, then the message on one row. */
	/* The same 18px sides as the filter card, so the level dots sit off the card edge and in line with its text. */
	.lines { list-style: none; padding: 0 18px !important; margin: 0; box-shadow: none !important; }
	.lines li { display: grid; grid-template-columns: 84px 128px minmax(0, 1fr); align-items: baseline; column-gap: 12px; padding: 9px 0; }
	.lines li + li { box-shadow: inset 0 1px 0 var(--line); }
	.lines li > time { font-family: var(--font-ui); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.text { font-family: var(--font-ui); font-size: 13.5px; font-weight: 400; font-variant-numeric: tabular-nums; line-height: 1.45; white-space: pre-wrap; overflow-wrap: anywhere; min-width: 0; color: var(--text); background: none; padding: 0; }
	@media (max-width: 600px) { .lines li { grid-template-columns: auto 1fr; row-gap: 4px; } .text { grid-column: 1 / -1; } }
</style>
