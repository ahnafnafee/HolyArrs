<!-- In-app updates: the mode, a downloaded version ready to install, progress, and going back one version. -->
<script lang="ts">
	import { untrack } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import '#lib/ui/sections.css';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import Confirm from '#lib/ui/Confirm.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { api, ApiError, message } from '../core/api.ts';
	import { dateTime } from '../core/format.ts';
	import { session } from '../core/session.svelte.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { flow, follow, plainly, read, startUpdate } from './flow.svelte.ts';
	import { canInstall, isView, same, type Ready, type InstallView as View, type Mode } from './steps.ts';
	import { plainVersion } from './update-notice.ts';


	let { canAct, latest, onchecked, onready }: { canAct: boolean; /** The newer version the Update row above names. */ latest?: string; /** Called after the check is turned on or off, and when the server turns out to be newer than this page. */ onchecked?: () => void; /** Tells the Update row above when it can install that version here, and what it does right now. */ onready?: (r: Ready | null) => void } = $props();

	let view = $state<View | null>(null);
	let busy = $state(false);
	let mode = $state<Mode>('off');
	let checkOn = $state(true);
	let proof = $state(false); // going back waits for the owner's password

	async function load() {
		try {
			view = await read();
			mode = view.mode;
			checkOn = view.check_on;
			// Started on another page, or by itself: this one follows it too.
			if (view.installing) follow(view);
			// The server is on the version the row above still offers, so the row is old.
			if (same(view.running, latest)) onchecked?.();
		} catch {
			view = null;
		}
	}
	$effect(() => {
		if (canAct) void untrack(load);
	});
	// What the update screen hears belongs here too.
	$effect(() => {
		if (flow.view) view = flow.view;
	});

	// A version that downloads by itself (Ask me, Automatic) is followed here; an update that runs is followed by flow.svelte.ts, over the restart.
	const moving = $derived(['downloading', 'checking', 'waiting', 'copying', 'restarting'].includes(view?.progress.phase ?? ''));
	$effect(() => {
		if (!moving || flow.run) return;
		const id = setInterval(async () => {
			try {
				view = await read();
				if (view.installing) follow(view);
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

	// An older version may not read what the update made of the data. The data
	// from before it then goes back too, which undoes changes: asked first, and
	// like a restore it wants a recent password.
	async function goBack(data = false) {
		let when = '';
		busy = true;
		proof = false;
		try {
			const v = await api.post<View>('/app/update/go-back', data ? { data } : undefined);
			if (!isView(v)) throw new TypeError('not an answer of HolyArrs');
			follow((view = v), true);
		} catch (e) {
			const said = e instanceof ApiError ? e.body : {};
			if (typeof said.data_from === 'string') when = dateTime(said.data_from);
			else if (said.code === 'reauth') {
				session.s.localRecent = false;
				proof = true;
			} else toasts.push(t('updates.inApp.goBackFailed'), 'fail', { body: plainly(e) });
		} finally {
			busy = false;
		}
		const version = plainVersion(view?.previous ?? '');
		if (when && (await ask(t('updates.inApp.goBackData', { version, when }), { yes: t('updates.inApp.goBack', { version }), danger: true }))) await goBack(true);
	}
	$effect(() => {
		if (proof && session.s.localRecent) void goBack(true);
	});

	const phaseSays = $derived.by(() => {
		const p = view?.progress;
		if (!p) return '';
		const version = plainVersion(p.version ?? '');
		switch (p.phase) {
			case 'downloading': return t('updates.inApp.downloading', { version });
			case 'checking': return t('updates.inApp.checking', { version });
			case 'waiting': return t('updates.inApp.waiting', { what: serverWords(p.message ?? '') });
			case 'copying': return t(p.back ? 'updates.inApp.goingBack' : 'updates.inApp.copying');
			case 'restarting': return t('updates.inApp.restarting');
			case 'failed': return t(p.back ? 'updates.inApp.goBackStopped' : 'updates.inApp.failed', { message: serverWords(p.message ?? '') });
			default: return '';
		}
	});
	$effect(() => {
		const on = !!flow.run && !flow.run.end;
		const ok = on || (!!view && canAct && session.can('users') && canInstall(view));
		// No button here still needs its reason beside "Update available".
		const says = on ? phaseSays : ok || !view ? '' : !session.can('users') ? t('updates.flow.admin') : t('updates.flow.image');
		onready?.(view || on ? { can: ok, down: !!view?.ready, busy: on, says, install: () => void startUpdate(latest) } : null);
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
				<div class="sx-row" class:wrap={proof}>
					<div class="sx-tx"><b>{t('updates.inApp.goBack', { version: plainVersion(view.previous) })}</b></div>
					{#if proof}
						<Confirm action="link" onCancel={() => (proof = false)}>{#snippet children()}{/snippet}</Confirm>
					{:else}
						<span class="sx-ac"><button type="button" class="sx-b q" disabled={busy} aria-busy={busy} onclick={() => goBack()} data-testid="in-app-go-back">{t('updates.inApp.goBack', { version: plainVersion(view.previous) })}</button></span>
					{/if}
				</div>
			{/if}
		</div>
		<p class="sx-note" style="padding:0">{view.source === 'update' ? t('updates.inApp.fromUpdate') : t('updates.inApp.fromImage')}</p>
	</section>
{/if}
