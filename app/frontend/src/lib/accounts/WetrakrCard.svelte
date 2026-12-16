<script lang="ts">
	// My account's WeTrakr card: my own WeTrakr sign-in, and what stays in step between my requests and my watchlist.
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Words from '#lib/ui/Words.svelte';
	import { onDestroy, onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { watchlistStateWord } from './watchlist.ts';
	import { showWetrakrCard, wetrakrURL, type MyWetrakr, type WetrakrDevice } from './wetrakr.ts';

	let me = $state<MyWetrakr | null>(null);
	let device = $state<WetrakrDevice | null>(null);
	let busy = $state(false);
	let error = $state('');
	let poll: ReturnType<typeof setTimeout> | undefined;
	let gone = false;

	const switches = [
		{ key: 'add', label: 'accounts.wetrakr.add', hint: 'accounts.wetrakr.addHint' },
		{ key: 'movies', label: 'accounts.wetrakr.movies', hint: 'accounts.account.limitApplies' },
		{ key: 'shows', label: 'accounts.wetrakr.shows', hint: 'accounts.account.wholeShow' }
	] as const;

	function stopPoll() {
		if (poll) clearTimeout(poll);
		poll = undefined;
	}

	const load = () => api.get<MyWetrakr>('/my/wetrakr').then((r) => (me = r)).catch(() => {});

	async function set(key: 'add' | 'movies' | 'shows', on: boolean) {
		if (!me) return;
		busy = true;
		try {
			me = await api.put<MyWetrakr>('/my/wetrakr', { movies: me.movies, shows: me.shows, add: me.add, [key]: on });
			toasts.push(t('accounts.account.settingsSaved'), 'ok');
		} catch (err) {
			toasts.push(t('accounts.account.saveFailed'), 'fail', { body: message(err) });
			await load();
		} finally {
			busy = false;
		}
	}

	async function start() {
		stopPoll();
		error = '';
		busy = true;
		try {
			device = await api.post<WetrakrDevice>('/my/wetrakr', {});
			check();
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	function check() {
		if (gone) return;
		poll = setTimeout(
			async () => {
				if (!device) return;
				try {
					const r = await api.post<{ state: string; status: MyWetrakr }>('/my/wetrakr/check', {});
					me = r.status;
					error = '';
					if (r.state === 'waiting') return check();
					device = null;
					if (r.state === 'signed_in') toasts.push(t('accounts.wetrakr.signedIn'), 'ok');
					else error = r.state === 'denied' ? t('accounts.wetrakr.denied') : t('accounts.wetrakr.expired');
				} catch (err) {
					error = message(err);
					// 409: there is no sign-in to wait for. Anything else passes, and the code is still good.
					if (err instanceof ApiError && err.status === 409) device = null;
					else check();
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
			me = await api.del<MyWetrakr>('/my/wetrakr');
			device = null;
			toasts.push(t('accounts.wetrakr.signedOut'), 'ok');
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	async function readNow() {
		busy = true;
		try {
			await api.post('/my/wetrakr/sync', {});
			toasts.push(t('accounts.wetrakr.reading'), 'info');
			setTimeout(() => void load(), 4000);
		} catch (err) {
			toasts.push(t('accounts.account.saveFailed'), 'fail', { body: message(err) });
		} finally {
			busy = false;
		}
	}

	onMount(() => void load());
	onDestroy(() => {
		gone = true;
		stopPoll();
	});
</script>

{#if showWetrakrCard(me) && me}
	<SettingsCard id="wetrakr-me" title={t('accounts.wetrakr.title')} description={t('accounts.wetrakr.desc')} icon="requests">
		<div class="srow signin">
			<div class="txt">
				<span class="label" data-testid="wetrakr-me-state">{me.signed_in ? t('accounts.wetrakr.signedInAs', { name: me.username || 'WeTrakr' }) : t('accounts.wetrakr.notSignedIn')}</span>
				<span class="hint"><a href="https://wetrakr.com/" target="_blank" rel="noopener noreferrer">{t('accounts.wetrakr.onSite')}</a></span>
			</div>
			<div class="ctl">
				{#if me.signed_in}
					<Button variant="secondary" disabled={busy} onclick={signOut}>{t('accounts.wetrakr.signOut')}</Button>
				{:else}
					<Button variant="primary" disabled={busy || !!device} aria-busy={busy || !!device} onclick={start}>{t('accounts.wetrakr.signIn')}</Button>
				{/if}
			</div>
		</div>
		{#if device}
			<p class="hint" data-testid="wetrakr-me-device" role="status">
				<Words key="accounts.wetrakr.steps" vars={{ url: wetrakrURL(device.verification_url).replace(/^https:\/\//, ''), code: device.user_code }} links={{ a: wetrakrURL(device.verification_url) }} codeClass="wetrakr-code" external />
			</p>
		{/if}
		{#if me.signed_in}
			{#each switches as s (s.key)}
				<div class="srow">
					<div class="txt"><span class="label">{t(s.label)}</span><span class="hint">{t(s.hint)}</span></div>
					<div class="ctl">
						<label class="switch">
							<input type="checkbox" checked={me[s.key]} disabled={busy || (!me.on && !me[s.key])} onchange={(e) => set(s.key, e.currentTarget.checked)} data-testid={`wetrakr-me-${s.key}`} />
							<span class="sw" aria-hidden="true"></span><span class="sr-only">{t(s.label)}</span>
						</label>
					</div>
				</div>
			{/each}
			{#if me.movies || me.shows}
				<div class="srow">
					<div class="txt">
						<span class="label">{t('accounts.account.lastRead')}</span>
						<span class="hint">{#if me.checked_at}<time datetime={me.checked_at}>{new Date(me.checked_at).toLocaleString(appLocale())}</time>{:else}{t('accounts.account.notYet')}{/if}</span>
					</div>
					<div class="ctl"><Button variant="secondary" disabled={busy || !me.on} onclick={readNow}>{t('accounts.account.readNow')}</Button></div>
				</div>
			{/if}
		{/if}
		{#if me.error}<p class="form-error" role="alert" data-testid="wetrakr-me-problem">{serverWords(me.error)}</p>{/if}
		{#if error}<p class="form-error" role="alert">{error}</p>{/if}
		{#if me.items.length}
			<ul class="wt-items" data-testid="wetrakr-me-items" aria-label={t('accounts.account.newest')}>
				{#each me.items as it, i (i)}
					<li title={it.note || undefined}>
						{#if it.url}<a href={it.url} target="_blank" rel="noopener noreferrer">{it.name}{#if it.year}&nbsp;({it.year}){/if}</a>{:else}<span>{it.name}</span>{/if}
						<span class="xs muted">{it.kind === 'show' ? t('accounts.account.kind.show') : t('accounts.account.kind.movie')} · {watchlistStateWord(it.state)}</span>
					</li>
				{/each}
			</ul>
		{/if}
	</SettingsCard>
{/if}

<style>
	.wt-items { list-style: none; margin: 8px 0 0; padding: 0; }
	.wt-items li { display: flex; flex-wrap: wrap; gap: 4px 12px; justify-content: space-between; padding: 6px 0; min-width: 0; overflow-wrap: anywhere; }
	/* On a phone the sign-in button goes under the words, as on the Trakt card. */
	@media (max-width: 600px) {
		.srow.signin { grid-template-columns: minmax(0, 1fr); row-gap: 8px; }
		.srow.signin > .ctl { justify-self: start; }
	}
	:global(.wetrakr-code) {
		font-size: 1.4em;
		font-weight: 700;
		letter-spacing: 0.12em;
		user-select: all;
	}
</style>
