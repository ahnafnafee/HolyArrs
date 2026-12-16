<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import { onMount } from 'svelte';
	import { api, message } from '#lib/core/api.ts';

	// An AI app asked to do something as this person; it waits here until they approve or deny it.
	type Item = { token: string; tool: string; client: string; approved: boolean; expires_in_s: number; tmdb_id?: string; kind?: string; name?: string; year?: number; choice?: string; library_folder?: string; plugin_tool?: string; args?: string };

	let items = $state<Item[] | null>(null);
	let error = $state('');
	let busy = $state('');
	let decided = $state<Record<string, 'approved' | 'denied'>>({});

	async function load() {
		try {
			items = (await api.get<{ approvals: Item[] }>('/ai/approvals')).approvals;
		} catch (e) {
			error = message(e);
		}
	}
	onMount(load);

	async function decide(it: Item, allow: boolean) {
		busy = it.token;
		error = '';
		try {
			await api.post(`/ai/approvals/${encodeURIComponent(it.token)}`, { allow });
			decided[it.token] = allow ? 'approved' : 'denied';
		} catch (e) {
			error = message(e);
			await load();
		} finally {
			busy = '';
		}
	}

	const label = (it: Item) => {
		if (it.plugin_tool) return t('arrapi.aiApprove.pluginTool', { tool: it.plugin_tool });
		const name = it.name ? (it.year ? `${it.name} (${it.year})` : it.name) : `TMDB ${it.tmdb_id ?? ''}`;
		return it.kind === 'show' ? t('arrapi.aiApprove.askShow', { name }) : t('arrapi.aiApprove.askMovie', { name });
	};
</script>

<svelte:head><title>{t('arrapi.aiApprove.title')} · HolyArrs</title></svelte:head>

<PageHeader title={t('arrapi.aiApprove.title')} />

<div class="wrap" data-testid="ai-approve">
	{#if error}<p class="notice warn">{error}</p>{/if}
	{#if !items}
		{#if !error}<p class="muted">{t('arrapi.aiApprove.loading')}</p>{/if}
	{:else if items.length === 0}
		<EmptyState icon="check" title={t('arrapi.aiApprove.none')} text={t('arrapi.aiApprove.noneBody')} />
	{:else}
		<p class="small muted">{t('arrapi.aiApprove.intro')}</p>
		{#each items as it (it.token)}
			<div class="card" data-testid="ai-approve-item">
				<h2>{label(it)}</h2>
				{#if it.choice}<p class="choice" data-testid="ai-approve-choice">{it.choice}</p>{/if}
				{#if it.library_folder}<p class="choice" data-testid="ai-approve-folder">{t('arrapi.aiApprove.folder', { name: it.library_folder })}</p>{/if}
				{#if it.plugin_tool && it.args && it.args !== '{}'}<pre class="args" data-testid="ai-approve-args">{it.args}</pre>{/if}
				<p class="small muted">
					{t('arrapi.aiApprove.via', { client: it.client || t('arrapi.aiApprove.anApp') })} · {t('arrapi.aiApprove.waits', { min: Math.max(1, Math.ceil(it.expires_in_s / 60)) })}
				</p>
				{#if decided[it.token] === 'approved' || (it.approved && !decided[it.token])}
					<p class="notice" data-testid="ai-approve-done">{t('arrapi.aiApprove.approved')}</p>
				{:else if decided[it.token] === 'denied'}
					<p class="notice" data-testid="ai-approve-done">{t('arrapi.aiApprove.denied')}</p>
				{:else}
					<div class="row">
						<Button variant="primary" type="button" onclick={() => decide(it, true)} disabled={!!busy} aria-busy={busy === it.token}>{t('arrapi.aiApprove.approve')}</Button>
						<Button variant="plain" type="button" onclick={() => decide(it, false)} disabled={!!busy}>{t('arrapi.aiApprove.deny')}</Button>
					</div>
				{/if}
			</div>
		{/each}
	{/if}
</div>

<style>
	.wrap {
		max-width: 560px;
		display: grid;
		gap: var(--s-3);
	}
	.card {
		padding: var(--s-5, 24px);
		border: 1px solid var(--line, rgba(255, 255, 255, 0.1));
		border-radius: var(--r-card, 12px);
		background: var(--surface-1, transparent);
	}
	h2 {
		font-size: var(--text-lg, 18px);
		font-weight: 500;
		margin: 0 0 var(--s-2);
		overflow-wrap: anywhere;
	}
	.choice {
		margin: 0 0 var(--s-2);
		overflow-wrap: anywhere;
	}
	.args {
		margin: 0 0 var(--s-2);
		padding: var(--s-2) var(--s-3);
		border-radius: var(--r-sm, 6px);
		background: var(--surface-2, rgba(255, 255, 255, 0.05));
		font-size: var(--text-sm, 13px);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		max-height: 240px;
		overflow: auto;
	}
	.row {
		display: flex;
		margin-top: var(--s-4);
		gap: var(--s-2);
		flex-wrap: wrap;
	}
</style>
