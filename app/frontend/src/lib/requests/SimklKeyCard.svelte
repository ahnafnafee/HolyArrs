<script lang="ts">
	// Settings › Lists & Tracking: the owner's Simkl app. Its client id
	// lets each person sign in with Simkl under My account.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	let masked = $state('');
	let key = $state('');
	let error = $state('');
	let saving = $state(false);

	onMount(async () => {
		masked = (await api.get<{ key: string }>('/settings/simkl-key').catch(() => ({ key: '' }))).key;
	});

	/** Saves the client id, the same way as the Trakt one. */
	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		if (!key.trim()) {
			error = t('settings.outsideLists.pasteSimklKey');
			return;
		}
		saving = true;
		try {
			masked = (await api.put<{ key: string }>('/settings/simkl-key', { key: key.trim() })).key;
			toasts.push(t('settings.outsideLists.simklKeySaved'), 'ok');
			key = '';
		} catch (err) {
			error = err instanceof ApiError && err.status === 403 ? t('settings.outsideLists.signInToChange') : message(err);
		} finally {
			saving = false;
		}
	}
</script>

<SettingsCard folds id="simkl-card" title={t('settings.outsideLists.simklKey')} description={masked ? t('settings.outsideLists.keySaved') : t('settings.outsideLists.notSet')}>
	<p class="small muted">{t('settings.outsideLists.simklInfo')}</p>
	<form onsubmit={save}>
		<Field id="simkl" label={masked ? t('settings.outsideLists.replaceSimklKey') : t('settings.outsideLists.pasteSimklKey')}>
			<input id="simkl" class="input mono" type="password" bind:value={key} autocomplete="off" spellcheck="false" />
		</Field>
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
		<div class="row"><Button type="submit" disabled={saving} aria-busy={saving}>{t('settings.outsideLists.save')}</Button></div>
	</form>
</SettingsCard>
