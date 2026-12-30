<script lang="ts">
	// The public address HolyArrs and its torrent clients use, to check a VPN. No service can name an address as a VPN's, so it only says when the two are the same.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import '#lib/ui/sections.css';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	interface IpView {
		setting: 'show' | 'warn' | 'off';
		own: string[];
		own_state: 'ok' | 'no_server' | 'failed' | '';
		downloaders: { name: string; ips: string[]; same: boolean }[];
	}

	let view = $state<IpView | null>(null);
	let gone = $state(false);
	let busy = $state(false);
	let err = $state('');

	async function load() {
		try {
			view = await api.get<IpView>('/settings/ip-check');
		} catch (e) {
			// An older server without the check: no card rather than an error.
			if (e instanceof ApiError && e.status === 404) gone = true;
			else err = message(e);
		}
	}

	async function save(setting: string) {
		busy = true;
		err = '';
		try {
			view = await api.put<IpView>('/settings/ip-check', { setting });
			toasts.push(t('health.ip.saved'), 'ok');
		} catch (e) {
			err = message(e);
		} finally {
			busy = false;
		}
	}

	onMount(load);
</script>

{#if !gone}
	<section class="sx-sec" id="ip-card" aria-labelledby="ip-title">
		<div class="sx-h"><h2 id="ip-title">{t('health.sx.network')}</h2></div>
		{#if view}
			<div class="sx-card" data-testid="ip-check">
				{#if view.setting !== 'off'}
					{@const ownText = view.own.length ? view.own.join(', ') : view.own_state === 'no_server' ? t('health.ip.noServer') : t('health.ip.failed')}
					{#each view.downloaders as d, i (i)}
						{@const known = d.ips.length > 0}
						<div class="sx-row">
							<span class="sx-ri" class:w={known && d.same} aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="8" /><path d="M4 12h16M12 4c2.5 2.3 2.5 13.7 0 16M12 4c-2.5 2.3-2.5 13.7 0 16" /></svg></span>
							<div class="sx-tx">
								<b>{t('health.ip.title')}</b>
								<small>HolyArrs {ownText} &middot; {d.name} {known ? d.ips.join(', ') : t('health.ip.notReported')}{#if known}{' ('}{d.same ? t('health.ip.sameWord') : t('health.ip.differentWord')}){/if}</small>
								{#if known}<small class:am={d.same}>{d.same ? t('health.ip.same') : t('health.ip.vpnOn')}</small>{:else}<small>{t('health.ip.showsOnce')}</small>{/if}
							</div>
						</div>
					{:else}
						<div class="sx-row">
							<span class="sx-ri" aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="8" /><path d="M4 12h16M12 4c2.5 2.3 2.5 13.7 0 16M12 4c-2.5 2.3-2.5 13.7 0 16" /></svg></span>
							<div class="sx-tx"><b>{t('health.ip.title')}</b><small>HolyArrs {ownText}</small></div>
						</div>
					{/each}
				{/if}
				<div class="sx-row wrap">
					<label class="sx-tx" for="ip-setting"><b>{t('health.ip.setting')}</b></label>
					<span class="sx-ac"><select id="ip-setting" class="sel" value={view.setting} disabled={busy} onchange={(e) => save(e.currentTarget.value)}>
						<option value="show">{t('health.ip.show')}</option>
						<option value="warn">{t('health.ip.warn')}</option>
						<option value="off">{t('health.ip.off')}</option>
					</select></span>
				</div>
			</div>
		{/if}
		{#if err}<p class="err" role="alert">{err}</p>{/if}
	</section>
{/if}

<style>
	label.sx-tx { flex-basis: auto; }
	.sel { height: 34px; max-width: 100%; padding: 0 10px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: var(--surface-3); color: var(--text); font: 600 13px/1 var(--font-ui); cursor: pointer; }
	.sel:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .sel { height: 40px; } }
	.err { margin: 0; font-size: 13px; color: var(--wait-text); }
</style>
