<script lang="ts">
	// Request rules: the owner's WeTrakr app key. With it, each person can sign in with WeTrakr under My account.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Words from '#lib/ui/Words.svelte';
	import { onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	type App = { client_id: string; has_secret: boolean };

	let app = $state<App | null>(null);
	let id = $state('');
	let typed = $state('');
	let error = $state('');
	let saving = $state(false);

	onMount(async () => {
		app = await api.get<App>('/settings/wetrakr').catch(() => null);
		id = app?.client_id ?? '';
	});

	async function put(body: { client_id: string; client_secret?: string }) {
		error = '';
		saving = true;
		try {
			app = await api.put<App>('/settings/wetrakr', body);
			id = app.client_id;
			typed = '';
			toasts.push(t('settings.requests.wetrakrSaved'), 'ok');
		} catch (err) {
			error = err instanceof ApiError && err.status === 403 ? t('settings.requests.wetrakrSignIn') : message(err);
		} finally {
			saving = false;
		}
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		void put(typed.trim() ? { client_id: id.trim(), client_secret: typed.trim() } : { client_id: id.trim() });
	}
</script>

{#if app}
	<SettingsCard id="wetrakr-watchlists" title={t('settings.requests.wetrakr')} description={t('settings.requests.wetrakrDesc')}>
		<p class="small muted"><Words key="settings.requests.wetrakrInfo" links={{ a: 'https://api.wetrakr.com/#/getting-started' }} external /></p>
		<form onsubmit={save}>
			<Field id="wetrakr-id" label={t('settings.requests.wetrakrId')}>
				<input id="wetrakr-id" class="input mono" bind:value={id} autocomplete="off" spellcheck="false" maxlength="512" />
			</Field>
			<Field id="wetrakr-secret" label={t('settings.requests.wetrakrSecret')}>
				<input id="wetrakr-secret" class="input mono" type="password" bind:value={typed} autocomplete="off" spellcheck="false" maxlength="512" />
			</Field>
			{#if app.has_secret}<p class="small muted">{t('settings.requests.wetrakrSecretKept')}</p>{/if}
			{#if error}<p class="form-error" role="alert">{error}</p>{/if}
			<div class="row">
				<Button type="submit" disabled={saving || (id.trim() === app.client_id && !typed.trim())} aria-busy={saving}>{t('settings.requests.wetrakrSave')}</Button>
				{#if app.client_id}
					<Button variant="secondary" disabled={saving} onclick={() => put({ client_id: '', client_secret: '' })}>{t('settings.requests.wetrakrRemove')}</Button>
				{/if}
			</div>
		</form>
	</SettingsCard>
{/if}
