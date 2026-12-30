<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import '#lib/ui/sections.css';
	import Releases from './Releases.svelte';
	import GoBack from './GoBack.svelte';
	import InApp from './InApp.svelte';
	import type { Ready } from './steps.ts';
	import { RELEASE_PAGES, plainVersion, releaseLink } from './update-notice.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { page } from '$app/state';
	import { api, message } from '../core/api.ts';
	import { ago, dateTime } from '../core/format.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import type { HealthCheck, UpdateInfo } from '../core/types.ts';

	type Update = UpdateInfo & { notes?: string };
	let {
		upd: real,
		docker,
		reader,
		checksKnown = true,
		canAct,
		onupd
	}: {
		upd: Update | null;
		/** True in a container; null until the app info loads. */
		docker: boolean | null;
		/** The trailers health check. */
		reader: HealthCheck | undefined;
		/** False when the health call failed, so a missing reader check means unknown. */
		checksKnown?: boolean;
		canAct: boolean;
		onupd: (u: Update) => void;
	} = $props();

	// Dev builds only: ?releases=demo fakes a one-release-behind state.
	const upd: Update | null = $derived(
		import.meta.env.DEV && page.url.searchParams.get('releases') === 'demo' && real
			? { ...real, on: true, newer: true, version: '1.3.2', latest: '1.4.0', checked_at: new Date().toISOString(), link: `${RELEASE_PAGES}tag/v1.4.0`, problem: undefined, no_release: false, notes: ['Status page with Health, Parts and Jobs.', 'Requests page shows live steps for each ask.', 'History keeps sign-ins and settings changes for a year.'].join('\n') }
			: real
	);
	let busy = $state(false);
	let ready = $state<Ready | null>(null);
	async function check() {
		busy = true;
		try {
			onupd(await api.post<Update>('/app/update/check'));
		} catch (e) {
			toasts.push(t('updates.check.failed'), 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}

	type Standing = 'loading' | 'off' | 'behind' | 'problem' | 'none' | 'current' | 'unchecked';
	const standing = $derived<Standing>(
		!upd ? 'loading' : !upd.on ? 'off' : upd.newer ? 'behind' : upd.problem ? 'problem' : upd.no_release ? 'none' : upd.checked_at ? 'current' : 'unchecked'
	);
	const said = $derived<Record<Standing, string>>({
		loading: '…',
		off: t('updates.said.off'),
		behind: t('updates.said.behind'),
		problem: t('updates.said.problem'),
		none: t('updates.said.none'),
		current: t('updates.said.current'),
		unchecked: t('updates.said.unchecked')
	});
	const link = $derived(releaseLink(upd?.link));
	// Read-only lines: what calls HolyArrs's own servers now.
	const outside = $derived(real?.outside);
	const outsideSays = (s: string) => t(s === 'on' ? 'updates.outside.on' : s === 'offline' ? 'updates.outside.offline' : 'updates.outside.off');

	// The subject starts with "Trailer reader"; keep only what follows it.
	const readerSays = $derived.by(() => {
		const rest = (reader?.subject ?? '').replace(/^Trailer reader,?\s*/, '');
		return rest ? rest[0].toUpperCase() + rest.slice(1) : t('updates.reader.none');
	});
	const readerTone = $derived(!reader ? 'none' : reader.state === 'ok' ? (reader.message ? 'wait' : 'ok') : reader.state === 'warning' ? 'wait' : 'fail');
</script>

<section class="sx-sec" aria-labelledby="s-upd" data-testid="status-updates">
	<div class="sx-h"><h2 id="s-upd">{t('health.sx.update')}</h2>{#if upd?.checked_at}<span class="sx-nt" title={dateTime(upd.checked_at)}>{t('health.sx.lastChecked', { when: ago(upd.checked_at) })}</span>{/if}</div>
	<div class="sx-card" data-standing={standing}>
		<div class="sx-row wrap">
			{#if standing === 'behind'}<i class="sx-wi" aria-hidden="true">!</i>{:else if standing === 'current'}<i class="sx-wi ok" aria-hidden="true">{'\u2713'}</i>{/if}
			<div class="sx-tx">
				{#if standing === 'behind' && upd?.latest}
					<b>{t('health.sx.versionTo', { from: upd.version ? plainVersion(upd.version) : '\u2026', to: plainVersion(upd.latest) })}</b>
					<small class="am">{ready?.says || (ready?.down ? t('health.sx.updateReady') : t('health.sx.updateSeen'))}</small>
				{:else if standing === 'current'}
					<b>{t('health.sx.upToDate')}</b>
					<small>{t('health.sx.youHave', { version: upd?.version ? plainVersion(upd.version) : '\u2026' })}</small>
				{:else}
					<b>{upd?.version ? plainVersion(upd.version) : '\u2026'}</b>
					<small class:am={standing === 'problem'}>{upd?.offline ? t('updates.offline') : said[standing]}{#if standing === 'problem' && upd?.problem} {upd.problem}{/if}</small>
				{/if}
			</div>
			<div class="sx-ac">
				{#if link}<a class="sx-b q" href={link} target="_blank" rel="noopener noreferrer">{standing === 'behind' ? t('updates.releases.title') : t('updates.band.whatChanged')}</a>{/if}
				{#if canAct && upd?.offline}<button type="button" class="sx-b q" disabled title={t('updates.offline')} data-testid="update-check-offline">{t('updates.band.checkNow')}</button>{/if}
				{#if canAct && upd?.on}<button type="button" class="sx-b q" aria-busy={busy} disabled={busy} onclick={check}>{upd.checked_at ? t('updates.band.checkAgain') : t('updates.band.checkNow')}</button>{/if}
				{#if canAct && standing === 'behind' && ready?.can}<button type="button" class="sx-b p" aria-busy={ready.busy} onclick={ready.install} data-testid="in-app-update-now">{t('health.sx.update')}</button>{/if}
			</div>
		</div>
	</div>
</section>

{#if outside}
	<section class="sx-sec" aria-labelledby="s-outside" data-testid="status-outside">
		<div class="sx-h"><h2 id="s-outside">{t('updates.outside.title')}</h2></div>
		<div class="sx-card">
			{#each [['metadata', t('updates.outside.metadata'), outside.metadata], ['addons', t('updates.outside.addons'), outside.addon_updates], ['app', t('updates.outside.app'), outside.update_check]] as [id, name, state] (id)}
				<div class="sx-row" data-testid="outside-{id}" data-state={state}><span class="sx-tx"><b>{name}</b></span><span class="sx-nt">{outsideSays(state)}</span></div>
			{/each}
		</div>
	</section>
{/if}

<Releases {upd} />

<InApp {canAct} latest={standing === 'behind' ? upd?.latest : undefined} onready={(r) => (ready = r)} onchecked={async () => { try { onupd(await api.get<Update>('/app/update')); } catch { /* the row keeps its last state */ } }} />

{#if !session.held('go_back')}<GoBack version={real?.version} {canAct} />{/if}
