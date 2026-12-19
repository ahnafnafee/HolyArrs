<!-- In-app updates: the mode, a downloaded version ready to install, progress, and going back one version. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import '#lib/ui/sections.css';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { plainVersion } from './update-notice.ts';

	type Mode = 'off' | 'ask' | 'auto';
	type View = {
		available: boolean;
		mode: Mode;
		mode_locked: boolean;
		check_on: boolean;
		/** HOLYARRS_OFFLINE is on: the check cannot be turned on. */
		offline?: boolean;
		source: 'image' | 'update';
		previous?: string;
		launch: { rollback?: string; exec_error?: string; chosen?: boolean; left?: string; to?: string };
		progress: { phase: string; version?: string; message?: string };
		ready?: string;
		one_way?: boolean;
		running: string;
	};

	let { canAct, onchecked, onready }: { canAct: boolean; /** Called after the check is turned on or off. */ onchecked?: () => void; /** Tells the Update row above when a downloaded version waits, and how to install it. */ onready?: (r: { busy: boolean; install: () => void } | null) => void } = $props();

	let view = $state<View | null>(null);
	let busy = $state(false);
	let mode = $state<Mode>('off');
	let checkOn = $state(true);

	async function load() {
		try {
			view = await api.get<View>('/app/update/install');
			mode = view.mode;
			checkOn = view.check_on;
		} catch {
			view = null;
		}
	}
	$effect(() => {
		if (canAct) load();
	});

	// While an update runs the page follows it; after the restart the server
	// answers again with the new version and the page reloads.
	const moving = $derived(['downloading', 'checking', 'waiting', 'copying', 'restarting'].includes(view?.progress.phase ?? ''));
	$effect(() => {
		if (!moving) return;
		const was = view?.running;
		const id = setInterval(async () => {
			try {
				const v = await api.get<View>('/app/update/install');
				if (v.running !== was) location.reload();
				view = v;
			} catch {
				// Restarting: the server is away for a few seconds.
			}
		}, 2000);
		return () => clearInterval(id);
	});

	async function setMode(m: Mode) {
		try {
			view = await api.put<View>('/app/update/mode', { mode: m });
			toasts.push(t('updates.inApp.saved'), 'ok');
		} catch (e) {
			mode = view?.mode ?? 'off';
			toasts.push(t('updates.inApp.saveFailed'), 'fail', { body: message(e) });
		}
	}

	// "Tell me about new versions": off means no update request at all, so
	// Ask me and Automatic cannot work either.
	async function setCheckOn() {
		try {
			view = await api.put<View>('/app/update/mode', { check_on: checkOn });
			toasts.push(t('updates.inApp.saved'), 'ok');
			onchecked?.();
		} catch (e) {
			checkOn = view?.check_on ?? true;
			toasts.push(t('updates.inApp.saveFailed'), 'fail', { body: message(e) });
		}
	}

	async function act(path: string, failed: string) {
		busy = true;
		try {
			view = await api.post<View>(path);
		} catch (e) {
			toasts.push(failed, 'fail', { body: message(e) });
		} finally {
			busy = false;
		}
	}

	const phaseSays = $derived.by(() => {
		const p = view?.progress;
		if (!p) return '';
		const version = plainVersion(p.version ?? '');
		switch (p.phase) {
			case 'downloading': return t('updates.inApp.downloading', { version });
			case 'checking': return t('updates.inApp.checking', { version });
			case 'waiting': return t('updates.inApp.waiting', { what: serverWords(p.message ?? '') });
			case 'copying': return t('updates.inApp.copying');
			case 'restarting': return t('updates.inApp.restarting');
			case 'failed': return t('updates.inApp.failed', { message: serverWords(p.message ?? '') });
			default: return '';
		}
	});
	$effect(() => {
		const ok = !!view?.ready && !moving && canAct;
		const b = busy;
		onready?.(ok ? { busy: b, install: () => act('/app/update/install', t('updates.inApp.updateFailed')) } : null);
	});
	$effect(() => () => onready?.(null));
</script>
{#if view && canAct}
	<section class="sx-sec" aria-labelledby="s-inapp" data-testid="in-app-updates">
		<div class="sx-h"><h2 id="s-inapp">{t('health.sx.updating')}</h2></div>
		<div class="sx-card">
			<label class="sx-row">
				<span class="sx-tx"><b>{t('updates.inApp.checkOn')}</b>{#if view.offline}<small data-testid="in-app-check-off">{t('updates.offline')}</small>{:else if !view.check_on}<small data-testid="in-app-check-off">{t('updates.inApp.checkOffHint')}</small>{:else}<small>{t('health.sx.noticeSub')}</small>{/if}</span>
				<span class="sx-sw"><input type="checkbox" bind:checked={checkOn} onchange={setCheckOn} disabled={!!view.offline} title={view.offline ? t('updates.offline') : undefined} data-testid="update-check-on" aria-label={t('updates.inApp.checkOn')} /></span>
			</label>
			{#if view.available}
				<div class="sx-row wrap">
					<div class="sx-tx"><b>{t('updates.inApp.mode')}</b>{#if view.check_on || mode !== 'off'}<small>{mode === 'auto' ? t('updates.inApp.autoHint') : mode === 'ask' ? t('updates.inApp.askHint') : t('updates.inApp.offHint')}</small>{/if}{#if view.mode_locked}<small>{t('updates.inApp.locked')}</small>{/if}</div>
					<div class="sx-ac">
						<SegmentedControl
							size="sm"
							options={[
								{ value: 'off', label: t('updates.inApp.off') },
								{ value: 'ask', label: t('updates.inApp.ask'), disabled: !view.check_on },
								{ value: 'auto', label: t('updates.inApp.auto'), disabled: !view.check_on }
							]}
							bind:value={mode}
							label={t('updates.inApp.mode')}
							testid="in-app-mode"
							onchange={setMode}
						/>
					</div>
				</div>
			{/if}
			{#if view.launch.chosen && view.launch.left}
				<div class="sx-row"><i class="sx-dot mu" aria-hidden="true"></i><div class="sx-tx"><small data-testid="in-app-went-back">{t('updates.inApp.wentBack', { to: plainVersion(view.launch.to ?? ''), left: plainVersion(view.launch.left) })}</small></div></div>
			{:else if view.launch.rollback}
				<div class="sx-row"><i class="sx-dot" aria-hidden="true"></i><div class="sx-tx"><small class="am" data-testid="in-app-rollback">{t('updates.inApp.rolledBack', { text: view.launch.rollback })}</small></div></div>
			{/if}
			{#if view.launch.exec_error}<div class="sx-row"><i class="sx-dot" aria-hidden="true"></i><div class="sx-tx"><small class="am">{t('updates.inApp.execError', { message: view.launch.exec_error })}</small></div></div>{/if}
			{#if phaseSays}<div class="sx-row"><i class="sx-dot" class:mu={view.progress.phase !== 'failed'} aria-hidden="true"></i><div class="sx-tx"><small class:am={view.progress.phase === 'failed'} aria-live="polite" data-testid="in-app-phase">{phaseSays}</small></div></div>{/if}
			{#if view.ready && view.one_way && !moving}
				<div class="sx-row"><i class="sx-dot" aria-hidden="true"></i><div class="sx-tx"><small class="am">{t('updates.inApp.oneWay')}</small></div></div>
			{/if}
			{#if view.previous && !moving}
				<div class="sx-row">
					<div class="sx-tx"><b>{t('updates.inApp.goBack', { version: plainVersion(view.previous) })}</b></div>
					<span class="sx-ac"><button type="button" class="sx-b q" disabled={busy} aria-busy={busy} onclick={() => act('/app/update/go-back', t('updates.inApp.goBackFailed'))} data-testid="in-app-go-back">{t('updates.inApp.goBack', { version: plainVersion(view.previous) })}</button></span>
				</div>
			{/if}
		</div>
		<p class="sx-note" style="padding:0">{view.source === 'update' ? t('updates.inApp.fromUpdate') : t('updates.inApp.fromImage')}</p>
	</section>
{/if}
