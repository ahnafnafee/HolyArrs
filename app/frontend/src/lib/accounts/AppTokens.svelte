<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { ago, dateTime } from '../core/format.ts';

	// Phone and TV apps signed in with an app sign-in (#1676): My account
	// (path /auth/app-tokens) or one person on the Users page
	// (path /users/<id>/app-tokens). Apps ask for their own; here they are
	// only listed and removed.

	type AppToken = { id: number; device: string; created_at: string; last_used_at?: string; expires_at: string };
	let { path }: { path: string } = $props();
	let rows = $state<AppToken[] | null>(null);
	let error = $state('');
	let busy = $state(false);

	async function load() {
		try {
			rows = (await api.get<{ app_tokens: AppToken[] }>(path)).app_tokens;
			error = '';
		} catch (e) {
			error = message(e);
		}
	}

	async function remove(a: AppToken) {
		busy = true;
		try {
			await api.del(`${path}/${a.id}`);
			toasts.push(t('accounts.appTokens.removed', { device: a.device }), 'ok');
			await load();
		} catch (e) {
			toasts.push(t('accounts.appTokens.failed'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}

	onMount(load);
</script>

{#if error}
	<p class="form-error" role="alert">{error}</p>
{:else if rows && rows.length > 0}
	<div class="apps" data-testid="app-tokens">
		<h3 class="small">{t('accounts.appTokens.title')}</h3>
		<ul>
			{#each rows as a (a.id)}
				<li data-testid="app-token">
					<span class="grow small">
						<b>{a.device}</b>
						<br /><span class="xs muted"
							>{#if a.last_used_at}{t('accounts.sessions.lastUsed')} <time datetime={a.last_used_at}>{ago(a.last_used_at)}</time>{:else}{t('accounts.appTokens.notUsed')}{/if} · {t(
								'accounts.appTokens.ends',
								{ when: dateTime(a.expires_at) }
							)}</span
						>
					</span>
					<Button variant="secondary" type="button" disabled={busy} onclick={() => remove(a)} aria-label={t('accounts.appTokens.removeLabel', { device: a.device })}
						>{t('accounts.appTokens.remove')}</Button>
				</li>
			{/each}
		</ul>
	</div>
{/if}

<style>
	.apps { margin-top: var(--s-4); padding-top: var(--s-3); border-top: 1px solid var(--line); }
	.apps h3 { font-weight: var(--weight-semibold); margin-bottom: 4px; }
	.apps li {
		display: flex;
		align-items: center;
		gap: var(--s-3);
		min-height: 52px;
		padding: 8px 0;
		border-top: 1px solid var(--line);
	}
	.apps li:first-child { border-top: 0; }
	.apps .grow { flex: 1; min-width: 0; overflow-wrap: anywhere; }
	@media (max-width: 600px) {
		.apps li > :global(.ui-btn) { flex: none; }
	}
</style>
