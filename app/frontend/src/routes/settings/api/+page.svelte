<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import AdminLinkButton from '#lib/ui/AdminLinkButton.svelte';
	import Button from '#lib/ui/Button.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import MoreOptions from '#lib/ui/MoreOptions.svelte';
	import { SeerrCard } from '#lib/arrapi/index.ts';
	import { curl, filterOps, groups, operations, type ApiOp, type Spec } from '#lib/arrapi/index.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
import { ago, date } from '#lib/core/format.ts';
import type { ApiKey } from '#lib/core/types.ts';

	let spec = $state<Spec | null>(null);
	let ops = $state<ApiOp[]>([]);
	let q = $state('');
	let error = $state('');
	let loading = $state(false);
	let open = $state<string | null>(null);
	const shown = $derived(groups(filterOps(ops, q)));
	const base = $derived(typeof location === 'undefined' ? to('/api/v1') : `${location.origin}${to('/api/v1')}`);
	const examples = $derived([
		{ what: t('settings.api.exHealth'), cmd: curl(base, 'GET', '/health') },
		{ what: t('settings.api.exTitles'), cmd: curl(base, 'GET', '/titles') },
		{ what: t('settings.api.exDownloads'), cmd: curl(base, 'GET', '/downloads/view') },
		{ what: t('settings.api.exFeed'), cmd: curl(base, 'POST', '/schedules/feed_check/run') }
	]);

	async function copy(text: string, done = t('settings.api.copied')) {
		try {
			if (!(await copyText(text))) throw new Error('copy');
			toasts.push(done, 'ok');
		} catch {
			toasts.push(t('settings.api.copyFailed'), 'fail', { body: t('settings.api.copyFailedBody') });
		}
	}


	// API keys for other apps: make one (shown once), see when each was last used, revoke.
	let keys = $state<ApiKey[]>([]);
	let keysNote = $state('');
	let label = $state('');
	let making = $state(false);
	let fresh = $state<{ key: string; label: string } | null>(null);

	function strongNote(e: unknown): string {
		return e instanceof ApiError && e.status === 403 ? t('arrapi.keys.signIn') : message(e);
	}

	async function loadKeys() {
		try {
			keys = (await api.get<{ keys: ApiKey[] }>('/auth/keys')).keys;
		} catch (e) {
			keysNote = strongNote(e);
		}
	}

	async function makeKey(e: SubmitEvent) {
		e.preventDefault();
		if (!label.trim()) return;
		making = true;
		try {
			const r = await api.post<{ id: number; label: string; key: string }>('/auth/keys', { label: label.trim() });
			fresh = { key: r.key, label: r.label };
			label = '';
			keys = (await api.get<{ keys: ApiKey[] }>('/auth/keys')).keys;
		} catch (err) {
			toasts.push(t('arrapi.keys.makeFail'), 'fail', { body: strongNote(err) });
		} finally {
			making = false;
		}
	}

	async function revoke(k: ApiKey) {
		if (!(await ask(t('arrapi.keys.revokeConfirm', { label: k.label }), { yes: t('ui.ask.revoke'), danger: true }))) return;
		try {
			await api.del(`/auth/keys/${k.id}`);
			keys = keys.filter((x) => x.id !== k.id);
			toasts.push(t('arrapi.keys.revoked'), 'ok');
		} catch (e) {
			toasts.push(t('arrapi.keys.revokeFail'), 'fail', { body: strongNote(e) });
		}
	}

	async function load() {
		loading = true;
		error = '';
		try {
			spec = await api.get<Spec>('/openapi.json');
			ops = operations(spec);
		} catch (e) {
			error = message(e);
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		void load();
		if (session.can('settings')) void loadKeys();
	});
</script>

<svelte:head><title>{t('core.settings.api.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.api.label')} />

<div class="sc-form">
<SettingsCard id="keys-card" title={t('settings.api.keysTitle')} description={t('settings.api.keysHint')}>
	{#if session.can('settings')}
		<form onsubmit={makeKey}>
			<div class="srow">
				<div class="txt"><label for="key-label">{t('arrapi.keys.name')}</label><span class="hint">{t('settings.api.nameHint')}</span></div>
				<div class="ctl">
					<input id="key-label" class="input" bind:value={label} placeholder={t('arrapi.keys.placeholder')} maxlength="64" autocomplete="off" />
					<Button icon="key" variant="primary" type="submit" disabled={making || !label.trim()} aria-busy={making}>{t('arrapi.keys.make')}</Button>
				</div>
			</div>
		</form>
		{#if keysNote}
			<div class="srow"><p class="notice warn">{keysNote}</p></div>
		{:else}
			{#if fresh}
				<div class="srow">
					<div class="fresh" role="status">
						<p class="small"><b>{fresh.label}</b>{t('arrapi.keys.freshBody')}</p>
						<code class="key mono">{fresh.key}</code>
						<div class="row acts">
							<Button icon="copy" type="button" onclick={() => copy(fresh?.key ?? '', t('arrapi.keys.copied'))}>{t('arrapi.keys.copy')}</Button>
							<Button variant="plain" type="button" onclick={() => (fresh = null)}>{t('arrapi.keys.close')}</Button>
						</div>
					</div>
				</div>
			{/if}
			{#each keys as k (k.id)}
				<div class="srow" data-testid="api-key">
					<div class="txt">
						<span class="label">{k.label} <span class="mono xs muted">{k.hint}</span></span>
						<span class="hint">{k.last_used_at ? t('arrapi.keys.madeUsed', { made: date(k.created_at), ago: ago(k.last_used_at) }) : t('arrapi.keys.madeNever', { made: date(k.created_at) })}</span>
					</div>
					<div class="ctl"><Button type="button" onclick={() => revoke(k)}>{t('arrapi.keys.revoke')}</Button></div>
				</div>
			{:else}
				<div class="srow">
					<div class="txt"><span class="label">{t('settings.api.yourKeys')}</span></div>
					<div class="ctl"><span class="hint">{t('arrapi.keys.none')}</span></div>
				</div>
			{/each}
		{/if}
	{/if}
	<div class="srow base" id="api-start">
		<div class="txt"><span class="label">{t('settings.api.baseTitle')}</span><span class="hint">{t('settings.api.baseHint')}</span></div>
		<div class="ctl">
			<div class="cmd address">
				<code data-testid="api-base">{base}</code>
				<Button variant="plain" type="button" onclick={() => copy(base)} aria-label={t('settings.api.copyBase')}><Icon name="copy" size={16} /></Button>
			</div>
		</div>
	</div>
</SettingsCard>

<SeerrCard />
</div>

<div class="ref">
<MoreOptions label={t('settings.api.reference')}>
	<SettingsCard title={t('settings.api.openapi')}>
		<div class="srow">
			<div class="txt"><span class="label mono">openapi.json</span><span class="hint">{t('settings.api.openapiHint')}</span></div>
			<div class="ctl"><AdminLinkButton href={to(`/api/v1/openapi.json`)} target="_blank" rel="noopener">{t('settings.api.openFile')}</AdminLinkButton></div>
		</div>
	</SettingsCard>

	{#if spec?.['x-holyarrs-scopes']}
		<div data-testid="api-scopes">
			<SettingsCard title={t('settings.api.scopes')}>
				{#each Object.entries(spec['x-holyarrs-scopes']) as [name, note] (name)}
					<div class="srow scope">
						<div class="txt"><span class="label mono">{name}</span></div>
						<p class="hint scope-note">{note}</p>
					</div>
				{/each}
			</SettingsCard>
		</div>
	{/if}

	<SettingsCard title={t('settings.api.examples')} description={t('settings.api.exampleHint')}>
		{#each examples as e (e.cmd)}
			<div class="srow">
				<div class="txt"><span class="label">{e.what}</span></div>
				<div class="below">
					<div class="cmd">
						<code class="mono xs">{e.cmd}</code>
						<Button variant="plain" type="button" onclick={() => copy(e.cmd)} aria-label={t('settings.api.copyWhat', { what: e.what })}><Icon name="copy" size={16} /></Button>
					</div>
				</div>
			</div>
		{/each}
	</SettingsCard>

	<div data-testid="api-routes">
		<SettingsCard id="api-routes" title={t('settings.api.routes')}>
			{#if error}
				<LoadError hasData={false} message={error} onretry={load} busy={loading} />
			{:else if !spec}
				<SkSettings rows={2} />
			{:else}
				<Field id="api-q" label={t('settings.api.find')}>
					<input id="api-q" class="input" type="search" bind:value={q} placeholder={t('settings.api.findExample')} autocomplete="off" />
				</Field>
				<p class="xs muted" role="status">{t('settings.api.count', { shown: filterOps(ops, q).length, total: ops.length })}</p>
				{#each shown as g (g.tag)}
					<h3>{g.tag}</h3>
					<ul class="ops">
						{#each g.ops as o (o.method + o.path)}
							{@const id = o.method + ' ' + o.path}
							<li data-testid="api-op">
								<button class="op" type="button" aria-expanded={open === id} onclick={() => (open = open === id ? null : id)}>
									<span class="m m-{o.method.toLowerCase()}">{o.method}</span>
									<code class="p">{o.path}</code>
									<span class="s small">{o.summary}</span>
								</button>
								{#if open === id}
									<div class="more small">
										<p>{o.description}</p>
										<p class="xs muted">{t('settings.api.scope')} <code>{o.scope}</code> · {t('settings.api.needs')} <code>{o.permission}</code></p>
									</div>
								{/if}
							</li>
						{/each}
					</ul>
				{/each}
			{/if}
		</SettingsCard>
	</div>
</MoreOptions>
</div>

<style>
	/* The reference fold keeps the page's own gap (the cards above) and the same left edge. */
	.ref :global(.more-options) { margin-top: 0; }
	.ref :global(.more-options > summary) { padding-inline: 0; }
	.ref :global(.more-body) { gap: 22px; padding-top: 0; }
	/* Addresses and commands are mono text with a copy button; Settings draws no box behind them. */
	.cmd {
		display: flex;
		align-items: center;
		gap: var(--s-2);
		min-height: 40px;
	}
	.cmd code {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
		padding-block: var(--s-2);
	}
	.cmd :global(button) { flex: none; min-width: var(--tap); min-height: var(--tap); }
	.base .cmd { max-width: 100%; }
	.scope { align-items: start; }
	.scope-note { margin: 0; overflow-wrap: anywhere; }
	/* A key just made: shown once, so it stands out until closed. */
	.fresh {
		grid-column: 1 / -1;
		display: flex;
		flex-direction: column;
		gap: var(--s-2);
		padding: var(--s-4);
		border: 1px solid var(--ha-red);
		background: var(--ha-red-soft);
		border-radius: var(--r-btn);
	}
	.key { word-break: break-all; font-size: 14px; }
	.acts { gap: var(--s-2); }
	.ops {
		list-style: none;
		padding: 0;
		margin: 0;
	}
	.ops li {
		border-top: 1px solid var(--line);
	}
	.op {
		display: flex;
		flex-wrap: wrap;
		gap: var(--s-2);
		align-items: baseline;
		width: 100%;
		text-align: left;
		background: none;
		border: 0;
		color: var(--text);
		padding: var(--s-2) 0;
		cursor: pointer;
		font: inherit;
	}
	.m {
		font-family: var(--font-mono);
		font-size: 0.75rem;
		font-weight: 600;
		min-width: 4.5em;
	}
	.p {
		font-family: var(--font-mono);
		font-size: 0.8125rem;
		overflow-wrap: anywhere;
		min-width: 0;
	}
	.s {
		color: var(--text-muted, var(--text));
	}
	.more {
		padding: 0 0 var(--s-3);
		overflow-wrap: anywhere;
	}
	code {
		font-family: var(--font-mono);
	}
	@media (max-width: 600px) {
		/* The address takes the row's width under its words, so the long URL wraps instead of squeezing them. */
		.srow.base { grid-template-columns: minmax(0, 1fr); row-gap: 8px; padding-block: 10px; }
		.srow.base > .ctl { justify-self: stretch; }
		.base .cmd { flex: 1; }
	}
	@media (max-width: 767px) and (pointer: coarse) {
		.op { min-height: 44px; }
	}
</style>
