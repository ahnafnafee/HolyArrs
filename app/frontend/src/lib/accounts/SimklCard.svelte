<script lang="ts">
	// My account's Simkl card: the person's own Simkl sign-in, and whether what they watch there counts as watched for them.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Words from '#lib/ui/Words.svelte';
	import { onDestroy, onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { activateLabel, activateURL, showSimklCard, type MySimkl, type SimklDevice } from './simkl.ts';

	let simkl = $state<MySimkl | null>(null);
	let device = $state<SimklDevice | null>(null);
	let busy = $state(false);
	let error = $state('');
	let poll: ReturnType<typeof setTimeout> | undefined;

	function stopPoll() {
		if (poll) clearTimeout(poll);
		poll = undefined;
	}

	async function setOn(on: boolean) {
		busy = true;
		try {
			simkl = await api.put<MySimkl>('/my/simkl', { on });
			toasts.push(t('accounts.account.settingsSaved'), 'ok');
		} catch (err) {
			toasts.push(t('accounts.account.saveFailed'), 'fail', { body: message(err) });
			simkl = await api.get<MySimkl>('/my/simkl').catch(() => simkl);
		} finally {
			busy = false;
		}
	}

	async function start() {
		stopPoll();
		error = '';
		busy = true;
		try {
			device = await api.post<SimklDevice>('/my/simkl', {});
			check();
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	function check() {
		poll = setTimeout(
			async () => {
				if (!device) return;
				try {
					const r = await api.post<{ state: string; status: MySimkl }>('/my/simkl/check', {});
					simkl = r.status;
					if (r.state === 'waiting') return check();
					device = null;
					if (r.state === 'signed_in') toasts.push(t('accounts.account.simklSignedIn'), 'ok');
					else error = t('accounts.account.simklExpired');
				} catch (err) {
					device = null;
					error = message(err);
				}
			},
			Math.max(device?.interval ?? 5, 1) * 1000
		);
	}

	async function signOut() {
		stopPoll();
		error = '';
		busy = true;
		try {
			simkl = await api.del<MySimkl>('/my/simkl');
			device = null;
			toasts.push(t('accounts.account.simklSignedOut'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	onMount(() => {
		api
			.get<MySimkl>('/my/simkl')
			.then((r) => (simkl = r))
			.catch(() => {});
	});
	onDestroy(stopPoll);
</script>

{#if showSimklCard(simkl) && simkl}
	<SettingsCard id="simkl-me" title={t('accounts.account.simkl')} description={t('accounts.account.simklDesc')} icon="tv">
		<div class="srow">
			<div class="txt"><span class="label">{t('accounts.account.simklBringIn')}</span><span class="hint">{t('accounts.account.simklBringInHint')}</span></div>
			<div class="ctl">
				<label class="switch">
					<input type="checkbox" checked={simkl.on} disabled={busy} onchange={(e) => setOn(e.currentTarget.checked)} data-testid="simkl-me-on" />
					<span class="sw" aria-hidden="true"></span><span class="sr-only">{t('accounts.account.simklBringIn')}</span>
				</label>
			</div>
		</div>
		<div class="srow signin">
			<div class="txt">
				<span class="label" data-testid="simkl-me-state">{simkl.signed_in ? t('accounts.account.simklSignedInState') : t('accounts.account.simklNotSignedIn')}</span>
			</div>
			<div class="ctl">
				{#if simkl.signed_in}
					<Button variant="secondary" disabled={busy} onclick={signOut}>{t('accounts.account.simklSignOut')}</Button>
				{:else}
					<Button variant="primary" disabled={busy || !!device} aria-busy={busy || !!device} onclick={start}>{t('accounts.account.simklSignIn')}</Button>
				{/if}
			</div>
		</div>
		{#if device}
			<p class="hint" data-testid="simkl-me-device" role="status">
				<Words key="accounts.account.simklDeviceSteps" vars={{ url: activateLabel(device.verification_url), code: device.user_code }} links={{ a: activateURL(device.verification_url) }} codeClass="simkl-code" external />
			</p>
		{/if}
		{#if simkl.problem && !simkl.signed_in}<p class="form-error" role="alert" data-testid="simkl-me-problem">{serverWords(simkl.problem)}</p>{/if}
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	</SettingsCard>
{/if}

<style>
	/* On a phone the sign-in button goes under the words, as on the media server link, so long words in any language keep the row's width. */
	@media (max-width: 600px) {
		.srow.signin { grid-template-columns: minmax(0, 1fr); row-gap: 8px; }
		.srow.signin > .ctl { justify-self: start; }
	}
	/* The code to type at Simkl: big enough to read across the room. */
	:global(.simkl-code) {
		font-size: 1.4em;
		font-weight: 700;
		letter-spacing: 0.12em;
		user-select: all;
	}
</style>
