<script lang="ts">
	// My account's Trakt card: the person's own Trakt sign-in, and whether what they watch there counts as watched for them.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Words from '#lib/ui/Words.svelte';
	import { onDestroy, onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { activateLabel, activateURL, showTraktCard, type MyTrakt, type TraktDevice } from './trakt.ts';

	let trakt = $state<MyTrakt | null>(null);
	let device = $state<TraktDevice | null>(null);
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
			trakt = await api.put<MyTrakt>('/my/trakt', { on });
			toasts.push(t('accounts.account.settingsSaved'), 'ok');
		} catch (err) {
			toasts.push(t('accounts.account.saveFailed'), 'fail', { body: message(err) });
			trakt = await api.get<MyTrakt>('/my/trakt').catch(() => trakt);
		} finally {
			busy = false;
		}
	}

	async function start() {
		stopPoll();
		error = '';
		busy = true;
		try {
			device = await api.post<TraktDevice>('/my/trakt', {});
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
					const r = await api.post<{ state: string; status: MyTrakt }>('/my/trakt/check', {});
					trakt = r.status;
					if (r.state === 'waiting') return check();
					device = null;
					if (r.state === 'signed_in') toasts.push(t('accounts.account.traktSignedIn'), 'ok');
					else error = r.state === 'denied' ? t('accounts.account.traktDenied') : t('accounts.account.traktExpired');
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
			trakt = await api.del<MyTrakt>('/my/trakt');
			device = null;
			toasts.push(t('accounts.account.traktSignedOut'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	onMount(() => {
		api
			.get<MyTrakt>('/my/trakt')
			.then((r) => (trakt = r))
			.catch(() => {});
	});
	onDestroy(stopPoll);
</script>

{#if showTraktCard(trakt) && trakt}
	<SettingsCard id="trakt-me" title={t('accounts.account.trakt')} description={t('accounts.account.traktDesc')} icon="tv">
		<div class="srow">
			<div class="txt"><span class="label">{t('accounts.account.traktBringIn')}</span><span class="hint">{t('accounts.account.traktBringInHint')}</span></div>
			<div class="ctl">
				<label class="switch">
					<input type="checkbox" checked={trakt.on} disabled={busy} onchange={(e) => setOn(e.currentTarget.checked)} data-testid="trakt-me-on" />
					<span class="sw" aria-hidden="true"></span><span class="sr-only">{t('accounts.account.traktBringIn')}</span>
				</label>
			</div>
		</div>
		<div class="srow signin">
			<div class="txt">
				<span class="label" data-testid="trakt-me-state">{trakt.signed_in ? t('accounts.account.traktSignedInAs', { name: trakt.username || 'Trakt' }) : t('accounts.account.traktNotSignedIn')}</span>
			</div>
			<div class="ctl">
				{#if trakt.signed_in}
					<Button variant="secondary" disabled={busy} onclick={signOut}>{t('accounts.account.traktSignOut')}</Button>
				{:else}
					<Button variant="primary" disabled={busy || !!device} aria-busy={busy || !!device} onclick={start}>{t('accounts.account.traktSignIn')}</Button>
				{/if}
			</div>
		</div>
		{#if device}
			<p class="hint" data-testid="trakt-me-device" role="status">
				<Words key="accounts.account.traktDeviceSteps" vars={{ url: activateLabel(device.verification_url), code: device.user_code }} links={{ a: activateURL(device.verification_url) }} codeClass="trakt-code" external />
			</p>
		{/if}
		{#if trakt.problem && !trakt.signed_in}<p class="form-error" role="alert" data-testid="trakt-me-problem">{serverWords(trakt.problem)}</p>{/if}
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	</SettingsCard>
{/if}

<style>
	/* On a phone the sign-in button goes under the words, as on the media server link, so long words in any language keep the row's width. */
	@media (max-width: 600px) {
		.srow.signin { grid-template-columns: minmax(0, 1fr); row-gap: 8px; }
		.srow.signin > .ctl { justify-self: start; }
	}
	/* The code to type at Trakt: big enough to read across the room. */
	:global(.trakt-code) {
		font-size: 1.4em;
		font-weight: 700;
		letter-spacing: 0.12em;
		user-select: all;
	}
</style>
