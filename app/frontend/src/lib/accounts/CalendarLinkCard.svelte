<script lang="ts">
	// My account's calendar link: the person's own feed address for Google Calendar, Apple Calendar or Thunderbird.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { feedAddress } from './calendar-link.ts';

	let on = $state<boolean | null>(null);
	let gone = $state(false);
	let made = $state<{ path: string; key: string } | null>(null);
	let mine = $state(false);
	let busy = $state(false);
	let error = $state('');

	const address = $derived(made ? feedAddress(location.origin, made.path, made.key, mine) : '');

	async function make() {
		busy = true;
		error = '';
		try {
			made = await api.post<{ path: string; key: string }>('/my/calendar-feed', {});
			on = true;
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function remove() {
		busy = true;
		error = '';
		try {
			await api.del('/my/calendar-feed');
			made = null;
			on = false;
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function copy() {
		try {
			if (!(await copyText(address))) throw new Error('copy');
			toasts.push(t('settings.users.linkCopied'), 'ok');
		} catch {
			toasts.push(t('settings.users.copyFailed'), 'fail');
		}
	}

	onMount(() => {
		api
			.get<{ on: boolean }>('/my/calendar-feed')
			.then((r) => (on = r.on))
			// No answer: the Calendar may be off for this person, so the card steps aside.
			.catch(() => (gone = true));
	});
</script>

<!-- The card holds its place while the link state loads, so the cards under it do not move. -->
{#if !gone}
<SettingsCard id="calendar-link" title={t('accounts.calendarLink.title')} description={t('accounts.calendarLink.desc')} icon="calendar">
	<div class="srow buttons">
		<div class="txt"><span class="label" data-testid="calendar-link-state" style:visibility={on === null ? 'hidden' : null}>{on ? t('accounts.calendarLink.on') : t('accounts.calendarLink.off')}</span></div>
		<div class="ctl">
			<Button variant={on ? 'secondary' : 'primary'} disabled={busy || on === null} onclick={make}>{on ? t('accounts.calendarLink.again') : t('accounts.calendarLink.make')}</Button>
			{#if on}<Button variant="secondary" disabled={busy} onclick={remove}>{t('accounts.calendarLink.remove')}</Button>{/if}
		</div>
	</div>
	{#if made}
		<div class="srow">
			<div class="txt"><label class="label" for="calendar-link-what">{t('accounts.calendarLink.what')}</label></div>
			<div class="ctl">
				<select id="calendar-link-what" class="input" value={mine ? 'mine' : 'library'} onchange={(e) => (mine = e.currentTarget.value === 'mine')}>
					<option value="library">{t('discover.calendar.wholeLibrary')}</option>
					<option value="mine">{t('discover.calendar.myFollows')}</option>
				</select>
			</div>
		</div>
		<div class="address">
			<input class="input" readonly value={address} aria-label={t('accounts.calendarLink.title')} data-testid="calendar-link-address" onfocus={(e) => e.currentTarget.select()} />
			<Button variant="primary" onclick={copy}>{t('settings.users.copy')}</Button>
		</div>
		<p class="hint" role="status">{t('settings.users.copyNow')} {t('accounts.calendarLink.cinema')}</p>
	{/if}
	{#if error}<p class="form-error" role="alert">{error}</p>{/if}
</SettingsCard>
{/if}

<style>
	.ctl { flex-wrap: wrap; }
	/* On a phone the buttons go under the words, so long words in any language keep the row's width. */
	@media (max-width: 600px) {
		.srow.buttons { grid-template-columns: minmax(0, 1fr); row-gap: 8px; }
		.srow.buttons > .ctl { justify-self: start; }
	}
	.address {
		display: flex;
		gap: 8px;
		padding-block: 8px;
	}
	.address input {
		flex: 1;
		min-width: 0;
	}
</style>
